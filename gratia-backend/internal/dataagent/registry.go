package dataagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"gratia/internal/db"
)

// Loader is the small slice of db.Queries the registry needs. Defined
// as an interface so tests can inject a fake without spinning up
// PostgreSQL. db.Queries satisfies it.
type Loader interface {
	ListEnabledDataAgents(ctx context.Context) ([]db.GratiaDataAgent, error)
	UpdateDataAgentStatus(ctx context.Context, arg db.UpdateDataAgentStatusParams) (db.GratiaDataAgent, error)
	UpsertDataAgentSchema(ctx context.Context, arg db.UpsertDataAgentSchemaParams) (db.GratiaDataAgentSchema, error)
}

// Registry holds the in-memory set of *Agent instances, keyed by
// data_agent_id. There is one Registry per process; the API pod and
// the worker pod each instantiate their own.
//
// V1 is read-only: the API never mutates data_agents from a request —
// changes go through the admin REST endpoints which also call
// Reload. The worker boots, loads everything, and serves from
// memory.
type Registry struct {
	mu        sync.RWMutex
	agents    map[uuid.UUID]*Agent
	queries   Loader
	booted    bool
	bootedAt  time.Time
	lastError string
	// backendOf decides which Backend a given data agent row should
	// get. In V1 the only choice is MemoryBackend; a future build tag
	// will route source_type=parquet to a DuckDB backend.
	backendOf func(a db.GratiaDataAgent) (Backend, error)
}

// NewRegistry returns a fresh registry. Use SetBackendOf to override
// the backend factory (handy in tests).
func NewRegistry(q Loader) *Registry {
	r := &Registry{
		agents:  make(map[uuid.UUID]*Agent),
		queries: q,
		backendOf: func(a db.GratiaDataAgent) (Backend, error) {
			// V1: all data agents use the in-memory backend. The real
			// DuckDB backend will be selected when source_type=parquet
			// and a worker-only build tag is enabled.
			_ = a
			return NewMemoryBackend(), nil
		},
	}
	return r
}

// SetBackendOf overrides the backend factory (used in tests).
func (r *Registry) SetBackendOf(fn func(a db.GratiaDataAgent) (Backend, error)) {
	r.mu.Lock()
	r.backendOf = fn
	r.mu.Unlock()
}

// LoadAll pulls every enabled data agent from the DB, builds an Agent
// for each, calls Boot() and updates the row's status / last_error /
// schema. Errors are recorded on the row but do not stop the loop: a
// single broken agent does not take down the worker. The first fatal
// error (the ListEnabledDataAgents call) is bubbled up so the caller
// can decide not to call SetBooted.
func (r *Registry) LoadAll(ctx context.Context) error {
	rows, err := r.queries.ListEnabledDataAgents(ctx)
	if err != nil {
		r.SetLastError(fmt.Sprintf("list enabled: %v", err))
		return fmt.Errorf("dataagent: list: %w", err)
	}

	r.mu.Lock()
	// Close old agents.
	for _, a := range r.agents {
		_ = a.Close()
	}
	r.agents = make(map[uuid.UUID]*Agent, len(rows))
	r.mu.Unlock()

	for _, row := range rows {
		backend, err := r.backendOf(row)
		if err != nil {
			r.markFailed(ctx, row.ID, fmt.Sprintf("backend factory: %v", err))
			continue
		}
		agent := New(agentConfigFromRow(row), backend)
		res, err := agent.Boot(ctx)
		if err != nil {
			_ = agent.Close()
			r.markFailed(ctx, row.ID, err.Error())
			continue
		}
		if _, err := r.queries.UpsertDataAgentSchema(ctx, db.UpsertDataAgentSchemaParams{
			DataAgentID: row.ID,
			SchemaJSON:  res.SchemaJSON,
			RowCount:    int64PtrToPgtype(res.RowCount),
		}); err != nil {
			_ = agent.Close()
			r.markFailed(ctx, row.ID, fmt.Sprintf("upsert schema: %v", err))
			continue
		}
		if _, err := r.queries.UpdateDataAgentStatus(ctx, db.UpdateDataAgentStatusParams{
			ID:     row.ID,
			Status: "ready",
		}); err != nil {
			_ = agent.Close()
			r.markFailed(ctx, row.ID, fmt.Sprintf("mark ready: %v", err))
			continue
		}
		r.mu.Lock()
		r.agents[row.ID] = agent
		r.mu.Unlock()
	}
	r.SetBooted()
	return nil
}

// Get returns the agent for the given id, or ErrNotFound.
func (r *Registry) Get(id uuid.UUID) (*Agent, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.agents[id]
	if !ok {
		return nil, ErrNotFound
	}
	return a, nil
}

// Len reports how many agents are loaded. Used by the /healthz probe.
func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.agents)
}

// SetBooted marks the registry as fully initialised. LoadAll calls
// this at the end of a successful boot; the /healthz probe returns
// 503 until SetBooted has been called. Idempotent.
func (r *Registry) SetBooted() {
	r.mu.Lock()
	r.booted = true
	r.bootedAt = time.Now()
	r.lastError = ""
	r.mu.Unlock()
}

// SetLastError records a fatal boot error (e.g. database unreachable
// at boot). The /healthz probe surfaces this in its body.
func (r *Registry) SetLastError(msg string) {
	r.mu.Lock()
	r.lastError = msg
	r.mu.Unlock()
}

// IsBooted reports whether SetBooted has been called.
func (r *Registry) IsBooted() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.booted
}

// BootedAt returns the timestamp of the last successful boot, or
// the zero time if never booted.
func (r *Registry) BootedAt() time.Time {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.bootedAt
}

// LastError returns the most recent fatal boot error.
func (r *Registry) LastError() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.lastError
}

// ErrNotFound is returned by Get when the agent is not loaded.
var ErrNotFound = errors.New("dataagent: not loaded")

func (r *Registry) markFailed(ctx context.Context, id uuid.UUID, msg string) {
	// Use a short timeout so a stuck DB does not block the boot loop.
	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, _ = r.queries.UpdateDataAgentStatus(c, db.UpdateDataAgentStatusParams{
		ID:        id,
		Status:    "failed",
		LastError: pgText(msg),
	})
}

func agentConfigFromRow(row db.GratiaDataAgent) AgentConfig {
	cfg := AgentConfig{
		ID:         row.ID.String(),
		Indicator:  row.Indicator,
		SourceType: row.SourceType,
		Validator:  DefaultConfig(),
	}
	if len(row.SourceConfig) > 0 {
		_ = json.Unmarshal(row.SourceConfig, &cfg.SourceConfig)
	}
	if len(row.SQLValidatorConfig) > 0 {
		var v ValidatorConfig
		if err := json.Unmarshal(row.SQLValidatorConfig, &v); err == nil {
			cfg.Validator = v
		}
	}
	return cfg
}
