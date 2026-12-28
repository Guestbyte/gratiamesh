// Package agentversions implements agent config versioning
// (docs/PLAN_AGENT_VERSIONING.md): entering-live snapshots (create = v1,
// publish/restore append the next version), a JSONB draft on the agents row,
// and legacy-update snapshot rewrites so eval stamping stays honest.
package agentversions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Snapshot source values (agent_versions.source).
const (
	SourceCreate        = "create"
	SourcePublish       = "publish"
	SourceRestore       = "restore"
	SourcePromptImprove = "prompt_improve"
)

// Sentinel errors mapped to HTTP status by handlers.
var (
	ErrNotFound      = errors.New("agent version not found")
	ErrNoPending     = errors.New("no pending draft to publish")
	ErrAlreadyLive   = errors.New("version already live")
	ErrAgentNotFound = errors.New("agent not found")
)

// Snapshot captures the versionable agent config (plan §3.1: editable
// config + quotas; avatar/indicator/agent_type/eval_suite_id excluded).
type Snapshot struct {
	Name                 string          `json:"name"`
	Description          *string         `json:"description,omitempty"`
	SystemPrompt         *string         `json:"system_prompt,omitempty"`
	LLMID                *uuid.UUID      `json:"llm_id,omitempty"`
	Temperature          *float64        `json:"temperature,omitempty"`
	Enabled              *bool           `json:"enabled,omitempty"`
	KnowledgeIDs         []uuid.UUID     `json:"knowledge_ids,omitempty"`
	ChatMemoryLimit      int             `json:"chat_memory_limit"`
	TokenQuota           json.RawMessage `json:"token_quota,omitempty"`
	RunBudget            json.RawMessage `json:"run_budget,omitempty"`
	RequireRagCitation   *bool           `json:"require_rag_citation,omitempty"`
	RequireLiteralQuotes *bool           `json:"require_literal_quotes,omitempty"`
	ReasoningEffort      *string         `json:"reasoning_effort,omitempty"`
	ContextPolicy        json.RawMessage `json:"context_policy,omitempty"`
	OrchestrationConfig  json.RawMessage `json:"orchestration_config,omitempty"`
	SandboxConfig        json.RawMessage `json:"sandbox_config,omitempty"`
}

// FieldChange is one field-level diff entry (plan §3.2).
type FieldChange struct {
	Field string `json:"field"`
	From  any    `json:"from,omitempty"`
	To    any    `json:"to,omitempty"`
}

// textPtr converts an optional text column into a Snapshot pointer.
func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

// floatPtr converts an optional float column into a Snapshot pointer.
func floatPtr(f pgtype.Float8) *float64 {
	if !f.Valid {
		return nil
	}
	v := f.Float64
	return &v
}

// boolPtr converts a plain bool into a Snapshot pointer (always present).
func boolPtr(b bool) *bool { return &b }

// rawJSON decodes stored JSONB bytes, normalizing empty/invalid to nil.
func rawJSON(raw []byte) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.RawMessage(raw)
}

// SnapshotFromAgent builds the snapshot of an agent's current live config.
func SnapshotFromAgent(a db.GratiaAgent) Snapshot {
	snap := Snapshot{
		Name:                 a.Name,
		Description:          textPtr(a.Description),
		SystemPrompt:         textPtr(a.SystemPrompt),
		Temperature:          floatPtr(a.Temperature),
		Enabled:              boolPtr(a.Enabled),
		KnowledgeIDs:         a.KnowledgeIds,
		ChatMemoryLimit:      int(a.ChatMemoryLimit),
		TokenQuota:           rawJSON(a.TokenQuota),
		RunBudget:            rawJSON(a.RunBudget),
		RequireRagCitation:   boolPtr(a.RequireRagCitation),
		RequireLiteralQuotes: boolPtr(a.RequireLiteralQuotes),
		ReasoningEffort:      textPtr(a.ReasoningEffort),
		ContextPolicy:        rawJSON(a.ContextPolicy),
		OrchestrationConfig:  rawJSON(a.OrchestrationConfig),
		SandboxConfig:        rawJSON(a.SandboxConfig),
	}
	if a.LLMID.Valid {
		id := a.LLMID.UUID
		snap.LLMID = &id
	}
	return snap
}

// SnapshotFromDraft decodes a stored draft_config JSONB.
func SnapshotFromDraft(raw []byte) (Snapshot, bool) {
	if len(raw) == 0 {
		return Snapshot{}, false
	}
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return Snapshot{}, false
	}
	return snap, true
}

// Marshal serializes a Snapshot for storage (draft_config / config_snapshot).
func Marshal(s Snapshot) []byte {
	b, err := json.Marshal(s)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// liveParamsFromSnapshot converts a Snapshot into UpdateAgentLiveConfig
// params. Fields outside the snapshot (indicator, agent_type, avatar,
// eval_suite_id, rag_mode, catalog bindings) are left untouched by the
// UPDATE — it only sets the versionable columns.
func liveParamsFromSnapshot(agentID uuid.UUID, snap Snapshot) db.UpdateAgentLiveConfigParams {
	p := db.UpdateAgentLiveConfigParams{
		ID:                   agentID,
		Name:                 snap.Name,
		Description:          stringFrom(snap.Description),
		SystemPrompt:         stringFrom(snap.SystemPrompt),
		Temperature:          pgFloat8(snap.Temperature),
		Enabled:              boolFrom(snap.Enabled),
		KnowledgeIds:         uuidSlice(snap.KnowledgeIDs),
		ChatMemoryLimit:      int32From(snap.ChatMemoryLimit),
		TokenQuota:           jsonBytes(snap.TokenQuota),
		RunBudget:            jsonBytes(snap.RunBudget),
		RequireRagCitation:   boolFrom(snap.RequireRagCitation),
		RequireLiteralQuotes: boolFrom(snap.RequireLiteralQuotes),
		ReasoningEffort:      pgText(snap.ReasoningEffort),
		ContextPolicy:        jsonBytes(snap.ContextPolicy),
		OrchestrationConfig:  jsonBytes(snap.OrchestrationConfig),
		SandboxConfig:        jsonBytes(snap.SandboxConfig),
	}
	if snap.LLMID != nil {
		p.LLMID = uuid.NullUUID{UUID: *snap.LLMID, Valid: true}
	}
	return p
}

func pgText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: *s != ""}
}

func pgFloat8(p *float64) pgtype.Float8 {
	if p == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *p, Valid: true}
}

func float64From(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func boolFrom(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

func stringFrom(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func int32From(v int) int32 {
	if v <= 0 {
		return 20
	}
	return int32(v)
}

func uuidSlice(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

func jsonBytes(raw json.RawMessage) []byte {
	if len(raw) == 0 {
		return nil
	}
	return []byte(raw)
}

// Diff compares two snapshots field by field. JSONB payloads compare by
// semantic equality (marshal-normalized). Returns changes in a stable
// field order for deterministic UI rendering.
func Diff(from, to Snapshot) []FieldChange {
	type cmp struct {
		name  string
		equal bool
		from  any
		to    any
	}
	jsonEq := func(a, b json.RawMessage) bool {
		if len(a) == 0 && len(b) == 0 {
			return true
		}
		var av, bv any
		_ = json.Unmarshal(a, &av)
		_ = json.Unmarshal(b, &bv)
		aj, _ := json.Marshal(av)
		bj, _ := json.Marshal(bv)
		return string(aj) == string(bj)
	}
	// deref prints the pointed value (or nil), never the pointer address.
	deref := func(p any) any {
		switch v := p.(type) {
		case nil:
			return nil
		case *string:
			if v == nil {
				return nil
			}
			return *v
		case *float64:
			if v == nil {
				return nil
			}
			return *v
		case *bool:
			if v == nil {
				return nil
			}
			return *v
		default:
			return p
		}
	}
	valEq := func(a, b any) bool {
		da, db := deref(a), deref(b)
		if da == nil && db == nil {
			return true
		}
		if da == nil || db == nil {
			return false
		}
		return fmt.Sprint(da) == fmt.Sprint(db)
	}
	uuidsEq := func(a, b []uuid.UUID) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}

	checks := []cmp{
		{"name", from.Name == to.Name, from.Name, to.Name},
		{"description", valEq(from.Description, to.Description), deref(from.Description), deref(to.Description)},
		{"system_prompt", valEq(from.SystemPrompt, to.SystemPrompt), promptPreview(from.SystemPrompt), promptPreview(to.SystemPrompt)},
		{"llm_id", uuidsEqualPtr(from.LLMID, to.LLMID), uuidString(from.LLMID), uuidString(to.LLMID)},
		{"temperature", valEq(from.Temperature, to.Temperature), deref(from.Temperature), deref(to.Temperature)},
		{"enabled", valEq(from.Enabled, to.Enabled), deref(from.Enabled), deref(to.Enabled)},
		{"knowledge_ids", uuidsEq(from.KnowledgeIDs, to.KnowledgeIDs), len(from.KnowledgeIDs), len(to.KnowledgeIDs)},
		{"chat_memory_limit", from.ChatMemoryLimit == to.ChatMemoryLimit, from.ChatMemoryLimit, to.ChatMemoryLimit},
		{"token_quota", jsonEq(from.TokenQuota, to.TokenQuota), jsonPreview(from.TokenQuota), jsonPreview(to.TokenQuota)},
		{"run_budget", jsonEq(from.RunBudget, to.RunBudget), jsonPreview(from.RunBudget), jsonPreview(to.RunBudget)},
		{"require_rag_citation", valEq(from.RequireRagCitation, to.RequireRagCitation), deref(from.RequireRagCitation), deref(to.RequireRagCitation)},
		{"require_literal_quotes", valEq(from.RequireLiteralQuotes, to.RequireLiteralQuotes), deref(from.RequireLiteralQuotes), deref(to.RequireLiteralQuotes)},
		{"reasoning_effort", valEq(from.ReasoningEffort, to.ReasoningEffort), deref(from.ReasoningEffort), deref(to.ReasoningEffort)},
		{"context_policy", jsonEq(from.ContextPolicy, to.ContextPolicy), jsonPreview(from.ContextPolicy), jsonPreview(to.ContextPolicy)},
		{"orchestration_config", jsonEq(from.OrchestrationConfig, to.OrchestrationConfig), jsonPreview(from.OrchestrationConfig), jsonPreview(to.OrchestrationConfig)},
		{"sandbox_config", jsonEq(from.SandboxConfig, to.SandboxConfig), jsonPreview(from.SandboxConfig), jsonPreview(to.SandboxConfig)},
	}
	out := make([]FieldChange, 0, len(checks))
	for _, c := range checks {
		if !c.equal {
			out = append(out, FieldChange{Field: c.name, From: c.from, To: c.to})
		}
	}
	return out
}

func promptPreview(p *string) any {
	if p == nil {
		return nil
	}
	if len(*p) > 80 {
		return (*p)[:80] + "…"
	}
	return *p
}

func jsonPreview(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return string(raw)
}

func uuidString(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

func uuidsEq(a, b []uuid.UUID) bool { return uuidsEqual(a, b) }

func uuidsEqualPtr(a, b *uuid.UUID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func uuidsEqual(a, b []uuid.UUID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// PublishOpts carries the publish/restore context.
type PublishOpts struct {
	Notes     string
	CreatedBy uuid.NullUUID
	// Source overrides the version source ('publish' default; tests use it).
	Source string
}

// Result wraps the published/updated agent plus the created version row.
type Result struct {
	Agent   db.GratiaAgent
	Version db.GratiaAgentVersion
}

// SaveDraft stores a draft snapshot on the agent row (plan §3: draft is
// working state; it never touches live and never creates versions).
func SaveDraft(ctx context.Context, q *db.Queries, agentID uuid.UUID, snap Snapshot, createdBy uuid.NullUUID) (db.GratiaAgent, error) {
	agent, err := q.GetAgentByID(ctx, agentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaAgent{}, ErrAgentNotFound
		}
		return db.GratiaAgent{}, fmt.Errorf("get agent: %w", err)
	}
	if snap.Name == "" {
		snap.Name = agent.Name
	}
	return q.UpdateAgentDraftConfig(ctx, db.UpdateAgentDraftConfigParams{
		ID:           agentID,
		DraftConfig:  Marshal(snap),
		DraftSavedBy: createdBy,
	})
}

// DiscardDraft clears the pending draft (draft returns to == live).
func DiscardDraft(ctx context.Context, q *db.Queries, agentID uuid.UUID) (db.GratiaAgent, error) {
	if _, err := q.GetAgentByID(ctx, agentID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaAgent{}, ErrAgentNotFound
		}
		return db.GratiaAgent{}, fmt.Errorf("get agent: %w", err)
	}
	return q.ClearAgentDraftConfig(ctx, agentID)
}

// Publish applies the pending draft to live as the next version.
// Returns ErrNoPending when there is no draft. Runs in a tx with the agent
// row locked (concurrent publish safety, original plan §9).
func Publish(ctx context.Context, pool *pgxpool.Pool, agentID uuid.UUID, opt PublishOpts) (Result, error) {
	return applyPublish(ctx, pool, agentID, opt)
}

// Restore applies version number vn to live as the next version (plan D3:
// 1-click rollback, never destructive — the live content already lives as
// the current version row, entering-live convention).
func Restore(ctx context.Context, pool *pgxpool.Pool, agentID uuid.UUID, versionNumber int32, opt PublishOpts) (Result, error) {
	return applyRestore(ctx, pool, agentID, versionNumber, opt)
}

func applyPublish(ctx context.Context, pool *pgxpool.Pool, agentID uuid.UUID, opt PublishOpts) (Result, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tq := db.New(tx)

	agent, err := lockAgent(ctx, tx, agentID)
	if err != nil {
		return Result{}, err
	}
	draft, ok := SnapshotFromDraft(agent.DraftConfig)
	if !ok {
		return Result{}, ErrNoPending
	}
	if snapEqual(SnapshotFromAgent(agent), draft) {
		return Result{}, ErrNoPending
	}

	version, updated, err := enterLive(ctx, tq, agent, draft, SourcePublishOr(opt.Source), opt)
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit publish: %w", err)
	}
	return Result{Agent: updated, Version: version}, nil
}

func applyRestore(ctx context.Context, pool *pgxpool.Pool, agentID uuid.UUID, versionNumber int32, opt PublishOpts) (Result, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tq := db.New(tx)

	agent, err := lockAgent(ctx, tx, agentID)
	if err != nil {
		return Result{}, err
	}
	target, err := tq.GetAgentVersionByNumber(ctx, db.GetAgentVersionByNumberParams{
		AgentID:       agentID,
		VersionNumber: versionNumber,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Result{}, ErrNotFound
		}
		return Result{}, fmt.Errorf("get version: %w", err)
	}
	snap, ok := SnapshotFromDraft(target.ConfigSnapshot)
	if !ok {
		return Result{}, fmt.Errorf("%w: corrupt snapshot v%d", ErrNotFound, versionNumber)
	}
	if versionNumber == agent.LiveVersionNumber && !hasDraft(agent) {
		return Result{}, ErrAlreadyLive
	}

	version, updated, err := enterLive(ctx, tq, agent, snap, SourceRestore, opt)
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit restore: %w", err)
	}
	return Result{Agent: updated, Version: version}, nil
}

// SourcePublishOr maps an empty override to the canonical publish source.
func SourcePublishOr(src string) string {
	if src == "" {
		return SourcePublish
	}
	return src
}

func hasDraft(a db.GratiaAgent) bool { return len(a.DraftConfig) > 0 }

const lockAgentSQL = `SELECT id FROM gratia.agents WHERE id = $1 FOR UPDATE`

func lockAgent(ctx context.Context, tx pgx.Tx, agentID uuid.UUID) (db.GratiaAgent, error) {
	// SELECT ... FOR UPDATE keeps publish/restore races serialized (two
	// admins publishing at once take turns; original plan §9).
	var id uuid.UUID
	if err := tx.QueryRow(ctx, lockAgentSQL, agentID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaAgent{}, ErrAgentNotFound
		}
		return db.GratiaAgent{}, fmt.Errorf("lock agent: %w", err)
	}
	agent, err := db.New(tx).GetAgentByID(ctx, agentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaAgent{}, ErrAgentNotFound
		}
		return db.GratiaAgent{}, fmt.Errorf("get agent: %w", err)
	}
	return agent, nil
}

// enterLive applies snap to the live row, creates the next agent_versions row
// (snapshot = what enters live), bumps live_version_number and clears the draft.
func enterLive(ctx context.Context, tq *db.Queries, agent db.GratiaAgent, snap Snapshot, source string, opt PublishOpts) (db.GratiaAgentVersion, db.GratiaAgent, error) {
	next := agent.LiveVersionNumber + 1

	updated, err := tq.UpdateAgentLiveConfig(ctx, liveParamsFromSnapshot(agent.ID, snap))
	if err != nil {
		return db.GratiaAgentVersion{}, db.GratiaAgent{}, fmt.Errorf("apply live config: %w", err)
	}
	updated.LiveVersionNumber = next
	if _, err := tq.SetAgentLiveVersionNumber(ctx, db.SetAgentLiveVersionNumberParams{
		ID:                agent.ID,
		LiveVersionNumber: next,
	}); err != nil {
		return db.GratiaAgentVersion{}, db.GratiaAgent{}, fmt.Errorf("bump version: %w", err)
	}
	if hasDraft(agent) {
		if _, err := tq.ClearAgentDraftConfig(ctx, agent.ID); err != nil {
			return db.GratiaAgentVersion{}, db.GratiaAgent{}, fmt.Errorf("clear draft: %w", err)
		}
	}
	version, err := tq.CreateAgentVersion(ctx, db.CreateAgentVersionParams{
		AgentID:        agent.ID,
		VersionNumber:  next,
		ConfigSnapshot: Marshal(snap),
		Source:         source,
		Notes:          pgText(&opt.Notes),
		CreatedBy:      opt.CreatedBy,
	})
	if err != nil {
		return db.GratiaAgentVersion{}, db.GratiaAgent{}, fmt.Errorf("create version: %w", err)
	}
	return version, updated, nil
}

// LegacyUpdate rewrites the snapshot of the current live version after a
// direct (non-draft) update, keeping eval stamping honest (plan §5). Best
// effort: a missing version row (e.g. agent created before backfill) is a
// no-op — the next publish/restore heals the history.
func LegacyUpdate(ctx context.Context, q *db.Queries, agent db.GratiaAgent) {
	_ = q.RewriteAgentVersionSnapshot(ctx, db.RewriteAgentVersionSnapshotParams{
		AgentID:        agent.ID,
		VersionNumber:  agent.LiveVersionNumber,
		ConfigSnapshot: Marshal(SnapshotFromAgent(agent)),
	})
}

// snapEqual compares two snapshots by canonical JSON.
func snapEqual(a, b Snapshot) bool {
	aj, bj := Marshal(a), Marshal(b)
	var av, bv any
	_ = json.Unmarshal(aj, &av)
	_ = json.Unmarshal(bj, &bv)
	ca, _ := json.Marshal(av)
	cb, _ := json.Marshal(bv)
	return string(ca) == string(cb)
}

// GetVersion fetches one version by number.
func GetVersion(ctx context.Context, q *db.Queries, agentID uuid.UUID, versionNumber int32) (db.GratiaAgentVersion, error) {
	v, err := q.GetAgentVersionByNumber(ctx, db.GetAgentVersionByNumberParams{
		AgentID:       agentID,
		VersionNumber: versionNumber,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaAgentVersion{}, ErrNotFound
		}
		return db.GratiaAgentVersion{}, fmt.Errorf("get version: %w", err)
	}
	return v, nil
}

// ListVersions returns all versions newest-first.
func ListVersions(ctx context.Context, q *db.Queries, agentID uuid.UUID) ([]db.GratiaAgentVersion, error) {
	out, err := q.ListAgentVersions(ctx, agentID)
	if err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}
	return out, nil
}
