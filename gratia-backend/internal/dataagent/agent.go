package dataagent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Backend is the engine the data agent runs SQL against. The V1 backend
// is an in-memory table; the production backend will be a DuckDB
// instance loaded with the agent's source (Parquet / CSV / knowledge).
// The Agent never imports the engine — only the interface.
type Backend interface {
	// Query runs a single SELECT statement. The contract is "the
	// validator already ran", so the implementation may trust the SQL
	// is read-only and bounded.
	Query(ctx context.Context, sql string) (Rows, error)
	// Name returns a short label for logs / health (e.g. "duckdb",
	// "memory-table").
	Name() string
	// Close releases any resources.
	Close() error
}

// Rows is a thin abstraction so a fake backend can be used in unit
// tests without pulling DuckDB. The contract is "Scan returns the row
// as a map"; we avoid database/sql-style typed Scan so the agent
// layer never needs to know the column types.
type Rows interface {
	// Columns returns the column names in order.
	Columns() []string
	// Next advances the row cursor. Returns false when there are no
	// more rows.
	Next() bool
	// Scan returns the current row as a map keyed by column name.
	// Values are any (string / int64 / float64 / time.Time / nil).
	Scan() (map[string]any, error)
	// Err returns the error from iteration, if any.
	Err() error
	// Close releases the row set.
	Close() error
}

// Agent is the per-row-of-data_agents instance: a validator + a
// Backend. The lifetime is: New() at boot, Boot() to materialise the
// source, Answer() for each user question, Close() at shutdown.
type Agent struct {
	cfg     AgentConfig
	backend Backend
}

// AgentConfig is the runtime view of a gratia.data_agents row. It is
// built by the loader (see Loader) from the db.GratiaDataAgent type.
type AgentConfig struct {
	ID           string
	Indicator    string
	SourceType   string
	SourceConfig SourceConfig
	Validator    ValidatorConfig
}

// SourceConfig is the unserialised form of data_agents.source_config.
// Currently V1 supports: parquet, csv (path on the worker filesystem)
// and knowledge (knowledge_id is resolved at boot to a query against
// the knowledge_chunks table).
type SourceConfig struct {
	// Path on the worker filesystem (parquet / csv).
	Path string `json:"path,omitempty"`
	// CSV-only.
	Delimiter string `json:"delimiter,omitempty"`
	// Knowledge-only.
	KnowledgeID string `json:"knowledge_id,omitempty"`
}

// New builds the agent from a config + a Backend. The backend decides
// whether the agent is "ready" — e.g. a DuckDB backend that fails to
// open the Parquet must return a non-nil error from Query() at the
// first call; the loader catches that and flips data_agents.status to
// 'failed'.
func New(cfg AgentConfig, backend Backend) *Agent {
	return &Agent{cfg: cfg, backend: backend}
}

// BootResult is reported to the loader so it can persist the schema
// into gratia.data_agent_schemas.
type BootResult struct {
	SchemaJSON json.RawMessage
	RowCount   int64
}

// Boot is called once at agent creation. In V1 with the fake backend it
// is a no-op that returns a stub schema; with a real DuckDB backend it
// will DESCRIBE the source and COUNT(*) it.
func (a *Agent) Boot(ctx context.Context) (BootResult, error) {
	// Smoke the backend so a misconfigured agent fails here and the
	// loader records last_error. The query must match what the backend
	// supports; the memory backend is the only one in V1 and it
	// understands 'SELECT ... FROM data LIMIT 1'.
	r, err := a.backend.Query(ctx, "SELECT * FROM data LIMIT 1")
	if err != nil {
		return BootResult{}, fmt.Errorf("dataagent: boot smoke failed: %w", err)
	}
	defer r.Close()
	if !r.Next() {
		return BootResult{}, fmt.Errorf("dataagent: boot smoke returned 0 rows")
	}

	// Stub schema: real backend will replace this with DESCRIBE.
	stub := json.RawMessage(`{"tables":[{"name":"data","columns":[{"name":"id","type":"BIGINT"},{"name":"name","type":"VARCHAR"},{"name":"amount","type":"BIGINT"}]}]}`)
	return BootResult{SchemaJSON: stub, RowCount: 1}, nil
}

// Answer is the user-facing entry point. It produces the SQL (V1
// deterministic stub: 'SELECT * FROM data LIMIT N'), validates it,
// runs it, and returns the rows + a small audit summary.
//
// In FASE 1+ the SQL generation is replaced by an LLM call. The
// contract is identical: a string goes in, validated+run SQL comes
// out.
func (a *Agent) Answer(ctx context.Context, question string) (AnswerResult, error) {
	started := time.Now()
	if strings.TrimSpace(question) == "" {
		return AnswerResult{}, ErrEmpty
	}

	// V1 deterministic stub. Real implementation calls the LLM.
	sql := fmt.Sprintf("SELECT * FROM data LIMIT %d", a.cfg.Validator.MaxRows)

	safe, err := Validate(sql, a.cfg.Validator)
	if err != nil {
		return AnswerResult{
			Question:     question,
			GeneratedSQL: sql,
			SQLValid:     false,
			SQLError:     err.Error(),
			DurationMs:   int(time.Since(started) / time.Millisecond),
		}, nil
	}

	rows, err := a.backend.Query(ctx, safe)
	if err != nil {
		return AnswerResult{
			Question:     question,
			GeneratedSQL: safe,
			SQLValid:     true,
			Error:        err.Error(),
			DurationMs:   int(time.Since(started) / time.Millisecond),
		}, nil
	}
	defer rows.Close()

	cols := rows.Columns()
	out := make([]map[string]any, 0, 16)
	for rows.Next() {
		if len(out) >= a.cfg.Validator.MaxRows {
			break
		}
		row, err := rows.Scan()
		if err != nil {
			return AnswerResult{
				Question:     question,
				GeneratedSQL: safe,
				SQLValid:     true,
				Error:        err.Error(),
				DurationMs:   int(time.Since(started) / time.Millisecond),
			}, nil
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return AnswerResult{
			Question:     question,
			GeneratedSQL: safe,
			SQLValid:     true,
			Error:        err.Error(),
			DurationMs:   int(time.Since(started) / time.Millisecond),
		}, nil
	}

	return AnswerResult{
		Question:     question,
		GeneratedSQL: safe,
		SQLValid:     true,
		Rows:         out,
		Columns:      cols,
		DurationMs:   int(time.Since(started) / time.Millisecond),
	}, nil
}

// Close releases the backend.
func (a *Agent) Close() error {
	if a.backend == nil {
		return nil
	}
	return a.backend.Close()
}

// AnswerResult is what the handler returns to the UI and what the
// loader writes into gratia.data_agent_invocations.
type AnswerResult struct {
	Question     string           `json:"question"`
	GeneratedSQL string           `json:"generatedSql,omitempty"`
	SQLValid     bool             `json:"sqlValid"`
	SQLError     string           `json:"sqlError,omitempty"`
	Columns      []string         `json:"columns,omitempty"`
	Rows         []map[string]any `json:"rows,omitempty"`
	DurationMs   int              `json:"durationMs"`
	Error        string           `json:"error,omitempty"`
}
