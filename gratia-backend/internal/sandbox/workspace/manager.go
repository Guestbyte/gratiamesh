package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sync"
	"time"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/observability"
	"gratia/internal/runstep"
	"gratia/internal/sandbox/egressproxy"
	"gratia/internal/sandbox/operator"
	"gratia/internal/storage"
	"gratia/internal/vaultresolve"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
)

const (
	reaperAdvisoryLockKey int64 = 88420139
	maxCommandHistory           = 80
	maxCommandSnippetLen        = 4096
)

// CommandRecord is stored in agent_sandbox_sessions.commands JSONB for Activity & log inspection.
type CommandRecord struct {
	ID         string    `json:"id"`
	RunID      string    `json:"run_id,omitempty"`
	ToolCallID string    `json:"tool_call_id,omitempty"`
	Tool       string    `json:"tool"`
	Command    string    `json:"command"`
	WorkDir    string    `json:"work_dir,omitempty"`
	Status     string    `json:"status"` // running | ok | error | timeout | cancelled
	ExitCode   int       `json:"exit_code"`
	DurationMs int64     `json:"duration_ms"`
	Stdout     string    `json:"stdout,omitempty"`
	Stderr     string    `json:"stderr,omitempty"`
	Truncated  bool      `json:"truncated,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
}

// Manager coordinates ephemeral agent Linux workspaces, quotas, hydration, artifacts, and reaping.
type Manager struct {
	Pool    *pgxpool.Pool
	Queries *db.Queries
	Runtime      operator.WorkspaceRuntime
	EgressClient *egressproxy.Client

	mu        sync.Mutex
	chatLocks map[uuid.UUID]*sync.Mutex
}

// NewManager creates a Manager backed by PostgreSQL and WorkspaceRuntime.
func NewManager(pool *pgxpool.Pool, queries *db.Queries, rt operator.WorkspaceRuntime) *Manager {
	if rt == nil {
		rt = operator.DefaultWorkspace()
	}
	return &Manager{
		Pool:      pool,
		Queries:   queries,
		Runtime:   rt,
		EgressClient: egressproxy.DefaultClientFromEnv(),
		chatLocks:    map[uuid.UUID]*sync.Mutex{},
	}
}

var (
	defaultMgrMu sync.RWMutex
	defaultMgr   *Manager
)

// SetDefaultManager installs the process-wide workspace Manager (called by server and worker).
func SetDefaultManager(m *Manager) {
	defaultMgrMu.Lock()
	defer defaultMgrMu.Unlock()
	defaultMgr = m
}

// DefaultManager returns the process-wide Manager, lazily initializing one if db.Pool is ready.
func DefaultManager(queries *db.Queries) *Manager {
	defaultMgrMu.RLock()
	m := defaultMgr
	defaultMgrMu.RUnlock()
	if m != nil {
		return m
	}
	if queries == nil && db.Pool != nil {
		queries = db.New(db.Pool)
	}
	return NewManager(db.Pool, queries, operator.DefaultWorkspace())
}

func (m *Manager) lockChat(chatSessionID uuid.UUID) func() {
	m.mu.Lock()
	l, ok := m.chatLocks[chatSessionID]
	if !ok {
		l = &sync.Mutex{}
		m.chatLocks[chatSessionID] = l
	}
	m.mu.Unlock()
	l.Lock()
	return l.Unlock
}

// LoadSettings loads global agent_sandbox_settings from PostgreSQL.
func (m *Manager) LoadSettings(ctx context.Context) GlobalSettings {
	if m.Queries == nil {
		return DefaultGlobalSettings()
	}
	raw, err := m.Queries.GetAgentSandboxSettings(ctx)
	if err != nil {
		return DefaultGlobalSettings()
	}
	return ParseGlobalSettings(raw)
}

// EnsureSession returns an active ready workspace for (chatSessionID, userID, agent),
// creating and hydrating one lazily if needed.
func (m *Manager) EnsureSession(
	ctx context.Context,
	chatSessionID, userID uuid.UUID,
	agent db.GratiaAgent,
	requestedInputs []string,
) (db.GratiaAgentSandboxSession, GlobalSettings, Config, error) {
	gs := m.LoadSettings(ctx)
	cfg := ParseConfig(agent.SandboxConfig)
	if !m.Runtime.Enabled() {
		return db.GratiaAgentSandboxSession{}, gs, cfg, fmt.Errorf("agent sandbox runtime is disabled on this server")
	}
	if gs.EmergencyStop {
		return db.GratiaAgentSandboxSession{}, gs, cfg, fmt.Errorf("agent sandboxes are halted by platform emergency stop")
	}
	if !gs.Enabled {
		return db.GratiaAgentSandboxSession{}, gs, cfg, fmt.Errorf("agent sandboxes are disabled by administrator")
	}
	if gs.IsAgentBlocked(agent.ID.String()) {
		return db.GratiaAgentSandboxSession{}, gs, cfg, fmt.Errorf("sandbox is blocked for this agent by administrator")
	}
	if !cfg.Enabled {
		return db.GratiaAgentSandboxSession{}, gs, cfg, fmt.Errorf("sandbox is not enabled on this agent")
	}
	// Admin switch always wins: downgrade to none if global internet was turned off.
	cfg.Network.Mode = gs.EffectiveNetworkMode(cfg)
	if err := ValidateConfig(&cfg, gs); err != nil {
		return db.GratiaAgentSandboxSession{}, gs, cfg, err
	}
	if cfg.Lifecycle == LifecyclePersistent && m.Runtime.RuntimeName() != "docker" {
		return db.GratiaAgentSandboxSession{}, gs, cfg, operator.ErrPersistenceDockerOnly
	}
	if err := m.CheckDailyActiveQuota(ctx, userID, gs); err != nil {
		return db.GratiaAgentSandboxSession{}, gs, cfg, err
	}
	if err := ValidateNoContextLeak(ctx, m.Queries, BindingsFromAgent(agent, cfg)); err != nil {
		audit.Record(ctx, m.Queries, audit.Event{
			Action:       "agent_sandbox.private_sources_denied",
			ResourceType: "agent",
			ResourceID:   agent.ID.String(),
			ResourceName: agent.Name,
			Summary:      "Runtime blocked internet sandbox: agent has private Gratia context bindings",
			Detail:       map[string]any{"reason": "context_leak_runtime_guard", "error": err.Error()},
		})
		return db.GratiaAgentSandboxSession{}, gs, cfg, err
	}
	if cfg.Network.Mode == NetworkModeInternet && m.EgressClient != nil {
		if serr := m.EgressClient.SyncAllowlist(ctx, gs.EgressAllowlist); serr != nil {
			log.Printf("[workspace] egress allowlist sync warning: %v", serr)
		}
	}

	sess, err := m.Queries.GetActiveAgentSandboxSessionByChat(ctx, chatSessionID)
	if err == nil {
		if sess.UserID != userID {
			return db.GratiaAgentSandboxSession{}, gs, cfg, fmt.Errorf("forbidden: sandbox belongs to another user")
		}
		// Re-check manifest permissions before reusing.
		var manifest []ManifestEntry
		_ = json.Unmarshal(sess.DataManifest, &manifest)
		if verr := VerifyManifestAccess(ctx, m.Queries, manifest); verr != nil {
			_ = m.destroySessionUnlocked(ctx, sess, "permission_revoked")
			return db.GratiaAgentSandboxSession{}, gs, cfg, verr
		}
		// Hydrate any new attachments or requested inputs. A live session is not
		// restored again: that would overwrite files written since it started.
		if herr := m.hydrate(ctx, sess, agent, userID, cfg, requestedInputs); herr != nil {
			return db.GratiaAgentSandboxSession{}, gs, cfg, herr
		}
		if refreshed, rerr := m.Queries.GetAgentSandboxSessionByID(ctx, sess.ID); rerr == nil {
			sess = refreshed
		}
		return sess, gs, cfg, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return db.GratiaAgentSandboxSession{}, gs, cfg, err
	}

	// Reserve capacity (queue up to 2 minutes if all global slots are busy).
	slot, err := m.waitForSlot(ctx, userID, gs)
	if err != nil {
		return db.GratiaAgentSandboxSession{}, gs, cfg, err
	}

	cfgBytes, _ := json.Marshal(cfg)
	ttl := time.Duration(gs.MaxTTLMinutes) * time.Minute
	expiresAt := time.Now().UTC().Add(ttl)

	sess, err = m.Queries.CreateAgentSandboxSession(ctx, db.CreateAgentSandboxSessionParams{
		ChatSessionID:  chatSessionID,
		UserID:         userID,
		AgentID:        agent.ID,
		AgentVersion:   agent.LiveVersionNumber,
		ConfigSnapshot: cfgBytes,
		Runtime:        m.Runtime.RuntimeName(),
		RuntimeID:      pgtype.Text{},
		Slot:           pgtype.Int4{Int32: int32(slot), Valid: true},
		Status:         "creating",
		ExpiresAt:      pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return db.GratiaAgentSandboxSession{}, gs, cfg, fmt.Errorf("create sandbox session row: %w", err)
	}

	var vaultGitHosts []string
	var vaultProxyToken string
	if cfg.Network.Mode == NetworkModeInternet && len(cfg.GitVaultBindings) > 0 {
		hosts, tok, verr := m.bindVaultGitSession(ctx, sess.ID, agent, cfg.GitVaultBindings, expiresAt)
		if verr != nil {
			_ = m.Queries.CloseAgentSandboxSession(ctx, db.CloseAgentSandboxSessionParams{
				ID:          sess.ID,
				Status:      "failed",
				CloseReason: pgtype.Text{String: truncateStr(verr.Error(), 240), Valid: true},
			})
			return db.GratiaAgentSandboxSession{}, gs, cfg, verr
		}
		vaultGitHosts = hosts
		vaultProxyToken = tok
	}

	img := gs.ResolveImage(cfg.Template)
	runtimeID, err := m.Runtime.Create(ctx, operator.WorkspaceCreateInput{
		SessionID:       sess.ID.String(),
		Template:        cfg.Template,
		Image:           img,
		Slot:            slot,
		NetworkMode:     cfg.Network.Mode,
		CPULimit:        gs.CPULimit,
		MemoryLimit:     gs.MemoryLimit,
		TTLSeconds:      gs.MaxTTLMinutes * 60,
		VaultGitHosts:   vaultGitHosts,
		VaultProxyToken: vaultProxyToken,
	})
	if err != nil {
		if m.EgressClient != nil && len(vaultGitHosts) > 0 {
			_ = m.EgressClient.DeleteVaultSession(context.Background(), sess.ID.String())
		}
		_ = m.Queries.CloseAgentSandboxSession(ctx, db.CloseAgentSandboxSessionParams{
			ID:          sess.ID,
			Status:      "failed",
			CloseReason: pgtype.Text{String: truncateStr(err.Error(), 240), Valid: true},
		})
		return db.GratiaAgentSandboxSession{}, gs, cfg, fmt.Errorf("start sandbox container: %w", err)
	}

	sess, err = m.Queries.UpdateAgentSandboxSessionState(ctx, db.UpdateAgentSandboxSessionStateParams{
		ID:        sess.ID,
		RuntimeID: pgtype.Text{String: runtimeID, Valid: true},
		Slot:      pgtype.Int4{Int32: int32(slot), Valid: true},
		Status:    "ready",
	})
	if err != nil {
		_ = m.Runtime.Delete(context.Background(), runtimeID, slot)
		return db.GratiaAgentSandboxSession{}, gs, cfg, err
	}

	metrics.AddAgentSandboxActive(cfg.Template, m.Runtime.RuntimeName(), 1)
	netLabel := ""
	if cfg.Network.Mode == NetworkModeInternet {
		netLabel = ", internet"
	}
	audit.Record(ctx, m.Queries, audit.Event{
		Action:       "agent_sandbox.session_created",
		ResourceType: "agent_sandbox_session",
		ResourceID:   sess.ID.String(),
		ResourceName: agent.Name,
		Summary:      fmt.Sprintf("Started %s sandbox (slot %d%s)", cfg.Template, slot, netLabel),
		Detail: map[string]any{
			"chat_session_id":  chatSessionID.String(),
			"agent_id":         agent.ID.String(),
			"agent_version":    agent.LiveVersionNumber,
			"template":         cfg.Template,
			"network_mode":     cfg.Network.Mode,
			"internet_enabled": cfg.Network.Mode == NetworkModeInternet,
			"runtime":          m.Runtime.RuntimeName(),
		},
	})

	// New persistent session: bring back the user's saved workspace for this agent.
	if cfg.Lifecycle == LifecyclePersistent {
		if rerr := m.RestoreSessionSnapshot(ctx, sess, cfg, gs); rerr != nil {
			// Keep the stored snapshot: closing must not save this unrestored workspace over it.
			_, _ = m.Pool.Exec(ctx, `UPDATE gratia.agent_sandbox_sessions SET config_snapshot = config_snapshot || '{"snapshot_restore_failed":true}'::jsonb WHERE id = $1`, sess.ID)
			if refreshed, gerr := m.Queries.GetAgentSandboxSessionByID(ctx, sess.ID); gerr == nil {
				sess = refreshed
			}
			_ = m.destroySessionUnlocked(ctx, sess, "snapshot_restore_failed")
			return db.GratiaAgentSandboxSession{}, gs, cfg, fmt.Errorf("no se pudo restaurar el espacio persistente del sandbox: %w", rerr)
		}
	}

	if herr := m.hydrate(ctx, sess, agent, userID, cfg, requestedInputs); herr != nil {
		return db.GratiaAgentSandboxSession{}, gs, cfg, herr
	}
	if refreshed, rerr := m.Queries.GetAgentSandboxSessionByID(ctx, sess.ID); rerr == nil {
		sess = refreshed
	}
	return sess, gs, cfg, nil
}

// hydrate loads /data inputs; a private-source request in an internet session is audited and returned to the model.
func (m *Manager) hydrate(ctx context.Context, sess db.GratiaAgentSandboxSession, agent db.GratiaAgent, userID uuid.UUID, cfg Config, inputs []string) error {
	if _, err := Hydrate(ctx, m.Pool, m.Queries, m.Runtime, sess, agent, userID, cfg, inputs); err != nil {
		if errors.Is(err, ErrInternetPrivateSources) {
			audit.Record(ctx, m.Queries, audit.Event{
				Action:       "agent_sandbox.private_sources_denied",
				ResourceType: "agent_sandbox_session",
				ResourceID:   sess.ID.String(),
				ResourceName: agent.Name,
				Summary:      "Denied private Gratia sources in an internet sandbox session",
				Detail:       map[string]any{"agent_id": agent.ID.String(), "inputs": inputs, "reason": "internet_private_sources_exclusion"},
			})
			return err
		}
		log.Printf("[workspace] hydrate warning session=%s: %v", sess.ID, err)
	}
	return nil
}

func (m *Manager) waitForSlot(ctx context.Context, userID uuid.UUID, gs GlobalSettings) (int, error) {
	deadline := time.Now().Add(2 * time.Minute)
	for {
		userCount, err := m.Queries.CountActiveAgentSandboxSessionsByUser(ctx, userID)
		if err != nil {
			return 0, err
		}
		if int(userCount) >= gs.MaxPerUser {
			return 0, fmt.Errorf("per-user sandbox limit reached (%d active)", gs.MaxPerUser)
		}
		totalCount, err := m.Queries.CountActiveAgentSandboxSessions(ctx)
		if err != nil {
			return 0, err
		}
		if int(totalCount) < gs.MaxConcurrent {
			usedRows, err := m.Queries.ListActiveAgentSandboxSlots(ctx)
			if err != nil {
				return 0, err
			}
			used := map[int]bool{}
			for _, s := range usedRows {
				if s.Valid {
					used[int(s.Int32)] = true
				}
			}
			for slot := 1; slot <= gs.MaxConcurrent; slot++ {
				if !used[slot] {
					return slot, nil
				}
			}
		}
		if time.Now().After(deadline) {
			return 0, fmt.Errorf("all %d sandbox slots are currently busy; please retry shortly", gs.MaxConcurrent)
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

// ExecCommand serializes a bash command inside the chat's sandbox, enforcing mandatory audit,
// Activity runstep emission, metrics, and bounded output persistence.
func (m *Manager) bindVaultGitSession(ctx context.Context, sessionID uuid.UUID, agent db.GratiaAgent, bindings []GitVaultBinding, expiresAt time.Time) ([]string, string, error) {
	if m.EgressClient == nil {
		return nil, "", fmt.Errorf("vault git proxy requires GRATIA_EGRESS_PROXY_CONTROL_URL")
	}
	tokBytes := make([]byte, 24)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, "", fmt.Errorf("generate vault proxy token: %w", err)
	}
	tok := hex.EncodeToString(tokBytes)
	rules := make([]egressproxy.VaultGitRule, 0, len(bindings))
	hosts := make([]string, 0, len(bindings))
	secretIDs := make([]string, 0, len(bindings))
	for _, b := range bindings {
		secUUID, err := uuid.Parse(b.VaultSecretID)
		if err != nil {
			return nil, "", fmt.Errorf("vault git binding %s: invalid secret id", b.Host)
		}
		plain, ok, err := vaultresolve.OpenRef(ctx, m.Pool, uuid.NullUUID{UUID: secUUID, Valid: true})
		if err != nil || !ok || plain == "" {
			return nil, "", fmt.Errorf("vault git binding %s: failed to resolve Vault secret: %w", b.Host, err)
		}
		rules = append(rules, egressproxy.VaultGitRule{
			Host:            b.Host,
			Username:        b.Username,
			Secret:          plain,
			AllowedPrefixes: b.AllowedPrefixes,
			AllowPush:       b.AllowPush,
		})
		hosts = append(hosts, b.Host)
		secretIDs = append(secretIDs, secUUID.String())
	}
	if err := m.EgressClient.SetVaultSession(ctx, egressproxy.VaultSession{
		SessionID: sessionID.String(),
		Token:     tok,
		Rules:     rules,
		ExpiresAt: expiresAt,
	}); err != nil {
		return nil, "", fmt.Errorf("register vault git session on egress-proxy: %w", err)
	}
	audit.Record(ctx, m.Queries, audit.Event{
		Action:       "agent_sandbox.vault_git_bound",
		ResourceType: "agent_sandbox_session",
		ResourceID:   sessionID.String(),
		ResourceName: agent.Name,
		Summary:      fmt.Sprintf("Bound Vault git proxy for %d host(s)", len(hosts)),
		Detail: map[string]any{
			"agent_id":         agent.ID.String(),
			"hosts":            hosts,
			"vault_secret_ids": secretIDs,
		},
	})
	return hosts, tok, nil
}

func (m *Manager) ExecCommand(
	ctx context.Context,
	chatSessionID, userID, runID uuid.UUID,
	toolCallID string,
	agent db.GratiaAgent,
	command, workDir string,
	timeoutSec int,
	inputs []string,
) (operator.WorkspaceExecResult, CommandRecord, error) {
	unlock := m.lockChat(chatSessionID)
	defer unlock()

	sess, gs, cfg, err := m.EnsureSession(ctx, chatSessionID, userID, agent, inputs)
	if err != nil {
		return operator.WorkspaceExecResult{}, CommandRecord{}, err
	}

	if timeoutSec <= 0 {
		timeoutSec = cfg.Limits.CommandTimeoutSeconds
	}
	if timeoutSec > gs.MaxCommandTimeoutSeconds {
		timeoutSec = gs.MaxCommandTimeoutSeconds
	}

	cmdID := uuid.NewString()[:12]
	// Mandatory audit BEFORE execution (fail closed if audit cannot be written).
	if err := audit.RecordRequired(ctx, m.Queries, audit.Event{
		Action:       "agent_sandbox.command_started",
		ResourceType: "agent_sandbox_session",
		ResourceID:   sess.ID.String(),
		ResourceName: agent.Name,
		Summary:      truncateStr("exec: "+redactSecrets(command), 140),
		Detail: map[string]any{
			"chat_session_id": chatSessionID.String(),
			"agent_id":        agent.ID.String(),
			"agent_version":   agent.LiveVersionNumber,
			"command_id":      cmdID,
			"run_id":          runID.String(),
		},
	}); err != nil {
		return operator.WorkspaceExecResult{}, CommandRecord{}, fmt.Errorf("audit required before sandbox exec: %w", err)
	}

	ctx, span := observability.StartSpan(ctx, "sandbox_exec",
		attribute.String("sandbox.template", cfg.Template),
		attribute.String("sandbox.runtime", m.Runtime.RuntimeName()),
		attribute.String("sandbox.session_id", sess.ID.String()),
	)
	defer span.End()

	stepID := "sandbox:" + cmdID
	runstep.Emit(ctx, runstep.Step{
		Kind:    "tool",
		Status:  "running",
		ID:      stepID,
		Tool:    ToolExec,
		Display: "Sandbox: " + truncateStr(command, 60),
		Detail:  truncateStr(command, 140),
	})

	rec := CommandRecord{
		ID:         cmdID,
		RunID:      runID.String(),
		ToolCallID: toolCallID,
		Tool:       ToolExec,
		Command:    redactSecrets(command),
		WorkDir:    workDir,
		Status:     "running",
		StartedAt:  time.Now().UTC(),
	}
	_, _ = m.Queries.UpdateAgentSandboxSessionState(ctx, db.UpdateAgentSandboxSessionStateParams{
		ID:     sess.ID,
		Status: "running",
	})
	_ = m.Queries.SetAgentSandboxCancelRequested(ctx, db.SetAgentSandboxCancelRequestedParams{
		ID:              sess.ID,
		CancelRequested: false,
	})
	m.upsertCommandRecord(ctx, sess.ID, rec)

	res, runErr := m.Runtime.Exec(ctx, operator.WorkspaceExecInput{
		RuntimeID:      sess.RuntimeID.String,
		CommandID:      cmdID,
		Command:        command,
		WorkDir:        workDir,
		TimeoutSeconds: timeoutSec,
	})

	rec.FinishedAt = time.Now().UTC()
	rec.DurationMs = res.DurationMs
	rec.ExitCode = res.ExitCode
	rec.Stdout = redactSecrets(truncateStr(res.Stdout, maxCommandSnippetLen))
	rec.Stderr = redactSecrets(truncateStr(res.Stderr, maxCommandSnippetLen))
	rec.Truncated = res.Truncated

	metricResult := "ok"
	stepStatus := "done"
	switch {
	case res.TimedOut:
		rec.Status = "timeout"
		metricResult = "timeout"
		stepStatus = "error"
	case res.Cancelled:
		rec.Status = "cancelled"
		metricResult = "cancelled"
		stepStatus = "error"
	case runErr != nil || res.ExitCode != 0:
		rec.Status = "error"
		metricResult = "error"
		stepStatus = "error"
	default:
		rec.Status = "ok"
	}

	m.upsertCommandRecord(ctx, sess.ID, rec)
	_, _ = m.Queries.UpdateAgentSandboxSessionState(ctx, db.UpdateAgentSandboxSessionStateParams{
		ID:     sess.ID,
		Status: "ready",
	})

	metrics.IncAgentSandboxCommand(cfg.Template, m.Runtime.RuntimeName(), metricResult)
	runstep.Emit(ctx, runstep.Step{
		Kind:    "tool",
		Status:  stepStatus,
		ID:      stepID,
		Tool:    ToolExec,
		Display: "Sandbox: " + truncateStr(command, 60),
		Detail:  truncateStr(fmt.Sprintf("exit=%d (%dms)", res.ExitCode, res.DurationMs), 140),
	})
	audit.Record(ctx, m.Queries, audit.Event{
		Action:       "agent_sandbox.command_finished",
		ResourceType: "agent_sandbox_session",
		ResourceID:   sess.ID.String(),
		ResourceName: agent.Name,
		Summary:      fmt.Sprintf("cmd %s %s (exit %d, %dms)", cmdID, rec.Status, res.ExitCode, res.DurationMs),
		Detail: map[string]any{
			"command_id":  cmdID,
			"status":      rec.Status,
			"exit_code":   res.ExitCode,
			"duration_ms": res.DurationMs,
		},
	})

	return res, rec, runErr
}

// StopChatSession stops any running command in the chat's active sandbox.
func (m *Manager) StopChatSession(ctx context.Context, chatSessionID, userID uuid.UUID, isAdmin bool) error {
	sess, err := m.Queries.GetActiveAgentSandboxSessionByChat(ctx, chatSessionID)
	if err != nil {
		return err
	}
	if !isAdmin && sess.UserID != userID {
		return fmt.Errorf("forbidden")
	}
	_ = m.Queries.SetAgentSandboxCancelRequested(ctx, db.SetAgentSandboxCancelRequestedParams{
		ID:              sess.ID,
		CancelRequested: true,
	})
	if sess.RuntimeID.Valid && sess.RuntimeID.String != "" {
		_ = m.Runtime.CancelExec(ctx, sess.RuntimeID.String, "")
	}
	return nil
}

// CloseChatSession destroys the active sandbox container for a chat session (used for reset and close).
func (m *Manager) CloseChatSession(ctx context.Context, chatSessionID, userID uuid.UUID, isAdmin bool, reason string) error {
	unlock := m.lockChat(chatSessionID)
	defer unlock()

	sess, err := m.Queries.GetActiveAgentSandboxSessionByChat(ctx, chatSessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !isAdmin && sess.UserID != userID {
		return fmt.Errorf("forbidden")
	}
	return m.destroySessionUnlocked(ctx, sess, reason)
}

// CloseSessionByID destroys a sandbox session by its ID (admin action).
func (m *Manager) CloseSessionByID(ctx context.Context, sessionID uuid.UUID, reason string) error {
	sess, err := m.Queries.GetAgentSandboxSessionByID(ctx, sessionID)
	if err != nil {
		return err
	}
	unlock := m.lockChat(sess.ChatSessionID)
	defer unlock()
	return m.destroySessionUnlocked(ctx, sess, reason)
}

// EmergencyStop destroys all active sessions (globally if agentID == uuid.Nil, or for one agent).
func (m *Manager) EmergencyStop(ctx context.Context, agentID uuid.UUID) (int, error) {
	var sessions []db.GratiaAgentSandboxSession
	var err error
	if agentID == uuid.Nil {
		sessions, err = m.Queries.ListActiveAgentSandboxSessions(ctx)
	} else {
		sessions, err = m.Queries.ListActiveAgentSandboxSessionsByAgent(ctx, agentID)
	}
	if err != nil {
		return 0, err
	}
	closed := 0
	for _, s := range sessions {
		if err := m.CloseSessionByID(ctx, s.ID, "emergency_stop"); err == nil {
			closed++
		}
	}
	return closed, nil
}

// CloseInternetSessions destroys all active sessions that were created with internet access.
func (m *Manager) CloseInternetSessions(ctx context.Context) (int, error) {
	sessions, err := m.Queries.ListActiveAgentSandboxSessions(ctx)
	if err != nil {
		return 0, err
	}
	closed := 0
	for _, s := range sessions {
		cfg := ParseConfig(s.ConfigSnapshot)
		if cfg.Network.Mode != NetworkModeInternet {
			continue
		}
		if err := m.CloseSessionByID(ctx, s.ID, "internet_disabled"); err == nil {
			closed++
		}
	}
	return closed, nil
}

func (m *Manager) destroySessionUnlocked(ctx context.Context, sess db.GratiaAgentSandboxSession, reason string) error {
	cfg := ParseConfig(sess.ConfigSnapshot)
	var snapshotBytes int64
	var st operator.WorkspaceStats
	if sess.RuntimeID.Valid && sess.RuntimeID.String != "" && m.Runtime.Enabled() {
		if sampled, serr := m.Runtime.Stats(ctx, sess.RuntimeID.String); serr == nil {
			st = sampled
		}
		var snapMark struct {
			RestoreFailed bool `json:"snapshot_restore_failed"`
		}
		_ = json.Unmarshal(sess.ConfigSnapshot, &snapMark)
		if cfg.Lifecycle == LifecyclePersistent && !snapMark.RestoreFailed && reason != "snapshot_restore_failed" {
			gs := m.LoadSettings(ctx)
			n, serr := m.SaveSessionSnapshot(ctx, sess, cfg, gs)
			if serr != nil {
				if errors.Is(serr, operator.ErrSnapshotTooLarge) {
					reason = reason + " (snapshot omitted: exceeds size limit)"
				} else if errors.Is(serr, ErrPersistentQuotaExceeded) {
					reason = reason + " (snapshot omitted: persistent storage quota exceeded)"
				} else {
					log.Printf("[workspace] save snapshot warning session=%s: %v", sess.ID, serr)
				}
			} else {
				snapshotBytes = n
			}
		}
	}
	slot := 0
	if sess.Slot.Valid {
		slot = int(sess.Slot.Int32)
	}
	if m.EgressClient != nil {
		_ = m.EgressClient.DeleteVaultSession(ctx, sess.ID.String())
	}
	if sess.RuntimeID.Valid && sess.RuntimeID.String != "" && m.Runtime.Enabled() {
		if err := m.Runtime.Delete(ctx, sess.RuntimeID.String, slot); err != nil {
			log.Printf("[workspace] delete runtime %s warning: %v", sess.RuntimeID.String, err)
		}
	}
	if err := m.Queries.CloseAgentSandboxSession(ctx, db.CloseAgentSandboxSessionParams{
		ID:          sess.ID,
		Status:      "closed",
		CloseReason: pgtype.Text{String: reason, Valid: reason != ""},
	}); err != nil {
		return err
	}
	activeSecs := int64(time.Since(sess.CreatedAt.Time).Seconds())
	if activeSecs < 1 {
		activeSecs = 1
	}
	metrics.AddAgentSandboxActiveSeconds(activeSecs)
	if m.Pool != nil {
		var artBytes int64
		_ = m.Pool.QueryRow(ctx, "SELECT COALESCE(SUM(size_bytes), 0)::bigint FROM gratia.agent_sandbox_artifacts WHERE sandbox_session_id = $1", sess.ID).Scan(&artBytes)
		_, _ = m.Pool.Exec(ctx, `
			UPDATE gratia.agent_sandbox_sessions
			SET active_seconds = $2, cpu_seconds = $3, peak_memory_bytes = $4, artifact_bytes = $5, snapshot_bytes = $6
			WHERE id = $1
		`, sess.ID, activeSecs, st.CPUSeconds, st.PeakMemoryBytes, artBytes, snapshotBytes)
	}
	if cfg.Network.Mode == NetworkModeInternet {
		m.drainEgressEvents(ctx)
	}
	metrics.AddAgentSandboxActive(cfg.Template, sess.Runtime, -1)
	audit.Record(ctx, m.Queries, audit.Event{
		Action:       "agent_sandbox.session_closed",
		ResourceType: "agent_sandbox_session",
		ResourceID:   sess.ID.String(),
		Summary:      "Closed sandbox session: " + reason,
	})
	return nil
}

func (m *Manager) upsertCommandRecord(ctx context.Context, sessionID uuid.UUID, rec CommandRecord) {
	sess, err := m.Queries.GetAgentSandboxSessionByID(ctx, sessionID)
	if err != nil {
		return
	}
	var list []CommandRecord
	if len(sess.Commands) > 0 {
		_ = json.Unmarshal(sess.Commands, &list)
	}
	updated := false
	for i := range list {
		if list[i].ID == rec.ID {
			list[i] = rec
			updated = true
			break
		}
	}
	if !updated {
		list = append(list, rec)
		if len(list) > maxCommandHistory {
			list = list[len(list)-maxCommandHistory:]
		}
	}
	if b, err := json.Marshal(list); err == nil {
		_ = m.Queries.UpdateAgentSandboxSessionCommands(ctx, db.UpdateAgentSandboxSessionCommandsParams{
			ID:       sessionID,
			Commands: b,
		})
	}
}

// StartReaper runs startup orphan reconciliation and a 1-minute loop (guarded by PG advisory lock)
// that reaps idle/expired sandboxes and 30-day expired artifacts.
func (m *Manager) StartReaper(ctx context.Context) {
	go func() {
		m.runReapCycle(ctx, true)
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.runReapCycle(ctx, false)
			}
		}
	}()
}

func (m *Manager) runReapCycle(ctx context.Context, reconcileOrphans bool) {
	if m.Pool == nil || m.Queries == nil {
		return
	}
	conn, err := m.Pool.Acquire(ctx)
	if err != nil {
		return
	}
	defer conn.Release()

	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", reaperAdvisoryLockKey).Scan(&locked); err != nil || !locked {
		return
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", reaperAdvisoryLockKey)
	}()

	gs := m.LoadSettings(ctx)
	if m.EgressClient != nil {
		if reconcileOrphans {
			_ = m.EgressClient.SyncAllowlist(ctx, gs.EgressAllowlist)
		}
		m.drainEgressEvents(ctx)
	}
	// 1. Reap idle & max-TTL sessions.
	expired, err := m.Queries.ListExpiredAgentSandboxSessions(ctx, int32(gs.DefaultIdleMinutes*60))
	if err == nil {
		for _, s := range expired {
			reason := "idle_timeout"
			if s.ExpiresAt.Valid && !s.ExpiresAt.Time.After(time.Now().UTC()) {
				reason = "max_ttl"
			}
			_ = m.CloseSessionByID(ctx, s.ID, reason)
		}
	}

	// 1a. Enforce daily active quota on running sessions.
	if activeList, aerr := m.Queries.ListActiveAgentSandboxSessions(ctx); aerr == nil {
		for _, s := range activeList {
			if qerr := m.CheckDailyActiveQuota(ctx, s.UserID, gs); qerr != nil {
				_ = m.CloseSessionByID(ctx, s.ID, "quota_exceeded")
			}
		}
	}

	// 1b. Reap expired persistent workspace snapshots.
	_ = m.ReapExpiredSnapshots(ctx)

	// 2. Startup orphan reconciliation: remove labeled agent-sandbox containers with no active DB session.
	if reconcileOrphans && m.Runtime != nil && m.Runtime.Enabled() {
		if live, lerr := m.Runtime.List(ctx); lerr == nil {
			active, _ := m.Queries.ListActiveAgentSandboxSessions(ctx)
			activeRT := map[string]bool{}
			for _, s := range active {
				if s.RuntimeID.Valid {
					activeRT[s.RuntimeID.String] = true
				}
			}
			for _, w := range live {
				if !activeRT[w.RuntimeID] {
					log.Printf("[workspace/reaper] removing orphan container %s (slot %d)", w.RuntimeID, w.Slot)
					_ = m.Runtime.Delete(ctx, w.RuntimeID, w.Slot)
				}
			}
		}
	}

	// 3. Delete expired artifacts (30-day retention).
	expiredArts, err := m.Queries.ListExpiredAgentSandboxArtifacts(ctx, 100)
	if err == nil {
		for _, art := range expiredArts {
			if storage.Default().Enabled() && art.StorageKey != "" {
				_ = storage.Default().Delete(ctx, art.StorageKey)
			}
			_ = m.Queries.DeleteAgentSandboxArtifact(ctx, art.ID)
		}
	}
}

var secretRedactors = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(bearer\s+)[a-z0-9._\-]{12,}`),
	regexp.MustCompile(`\b(sk-[a-zA-Z0-9_\-]{16,}|ghp_[a-zA-Z0-9]{20,}|github_pat_[a-zA-Z0-9_]{20,}|xox[baprs]-[a-zA-Z0-9\-]{10,})\b`),
}

func redactSecrets(s string) string {
	for _, re := range secretRedactors {
		s = re.ReplaceAllString(s, "[REDACTED]")
	}
	return s
}

func truncateStr(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func (m *Manager) drainEgressEvents(ctx context.Context) {
	if m.EgressClient == nil || m.Queries == nil {
		return
	}
	events, err := m.EgressClient.DrainEvents(ctx)
	if err != nil || len(events) == 0 {
		return
	}
	for _, ev := range events {
		decision := "denied"
		action := "agent_sandbox.egress_denied"
		if ev.Allowed {
			decision = "allowed"
			action = "agent_sandbox.egress_allowed"
		}
		metrics.IncAgentSandboxEgress(decision)
		audit.Record(ctx, m.Queries, audit.Event{
			Action:       action,
			ResourceType: "agent_sandbox_egress",
			ResourceID:   ev.SessionID,
			ResourceName: ev.Host,
			Summary:      fmt.Sprintf("egress %s %s:%s (%s)", decision, ev.Host, ev.Port, ev.Reason),
			Detail: map[string]any{
				"host":       ev.Host,
				"port":       ev.Port,
				"allowed":    ev.Allowed,
				"reason":     ev.Reason,
				"session_id": ev.SessionID,
			},
		})
	}
}
