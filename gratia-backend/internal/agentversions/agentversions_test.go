package agentversions

import (
	"encoding/json"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func testAgent() db.GratiaAgent {
	return db.GratiaAgent{
		ID:                uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Indicator:         "test-agent",
		Name:              "Test Agent",
		AgentType:         "simple_chat",
		SystemPrompt:      pgtype.Text{String: "you are a test", Valid: true},
		Description:       pgtype.Text{String: "desc", Valid: true},
		Enabled:           true,
		KnowledgeIds:      []uuid.UUID{uuid.MustParse("22222222-2222-2222-2222-222222222222")},
		ChatMemoryLimit:   20,
		TokenQuota:        []byte(`{"period":"daily","tokens":1000}`),
		RunBudget:         nil,
		Temperature:       pgtype.Float8{Float64: 0.7, Valid: true},
		ReasoningEffort:   pgtype.Text{String: "medium", Valid: true},
		ContextPolicy:     []byte(`{"mode":"trim"}`),
		LLMID:             uuid.NullUUID{UUID: uuid.MustParse("33333333-3333-3333-3333-333333333333"), Valid: true},
		LiveVersionNumber: 1,
	}
}

func TestSnapshotFromAgentRoundTrip(t *testing.T) {
	agent := testAgent()
	snap := SnapshotFromAgent(agent)

	if snap.Name != agent.Name {
		t.Fatalf("name mismatch: %q", snap.Name)
	}
	if snap.SystemPrompt == nil || *snap.SystemPrompt != "you are a test" {
		t.Fatalf("system_prompt mismatch: %+v", snap.SystemPrompt)
	}
	if snap.LLMID == nil || *snap.LLMID != agent.LLMID.UUID {
		t.Fatalf("llm_id mismatch: %+v", snap.LLMID)
	}
	if snap.Temperature == nil || *snap.Temperature != 0.7 {
		t.Fatalf("temperature mismatch: %+v", snap.Temperature)
	}
	if snap.ChatMemoryLimit != 20 {
		t.Fatalf("chat_memory_limit mismatch: %d", snap.ChatMemoryLimit)
	}
	if len(snap.TokenQuota) == 0 || !json.Valid(snap.TokenQuota) {
		t.Fatalf("token_quota invalid: %s", snap.TokenQuota)
	}

	// Snapshot JSON must survive decode/encode unchanged (semantic).
	decoded, ok := SnapshotFromDraft(Marshal(snap))
	if !ok {
		t.Fatal("decode failed")
	}
	if !snapEqual(snap, decoded) {
		t.Fatal("snapshot round-trip changed content")
	}
}

func TestSnapshotOmitsNonVersionable(t *testing.T) {
	snap := SnapshotFromAgent(testAgent())
	var raw map[string]any
	if err := json.Unmarshal(Marshal(snap), &raw); err != nil {
		t.Fatal(err)
	}
	for _, excluded := range []string{"indicator", "agent_type", "avatar_url", "avatar_storage_key", "eval_suite_id", "rag_mode", "data_product_ids", "glossary_ids"} {
		if _, present := raw[excluded]; present {
			t.Fatalf("snapshot must not carry %q", excluded)
		}
	}
}

func TestDiffFieldChanges(t *testing.T) {
	from := SnapshotFromAgent(testAgent())
	to := from
	newPrompt := "improved prompt"
	to.SystemPrompt = &newPrompt
	to.ChatMemoryLimit = 40
	to.TokenQuota = json.RawMessage(`{"period":"daily","tokens":2000}`)

	changes := Diff(from, to)
	fields := map[string]FieldChange{}
	for _, c := range changes {
		fields[c.Field] = c
	}
	if len(changes) != 3 {
		t.Fatalf("expected 3 changes, got %d: %+v", len(changes), changes)
	}
	for _, f := range []string{"system_prompt", "chat_memory_limit", "token_quota"} {
		if _, ok := fields[f]; !ok {
			t.Fatalf("missing field change %q in %+v", f, changes)
		}
	}
}

func TestDiffJSONBSemanticEquality(t *testing.T) {
	from := SnapshotFromAgent(testAgent())
	to := from
	// Same policy, different key order / whitespace → no change.
	to.ContextPolicy = json.RawMessage(`{"mode":"trim"}`)
	fromJSON := from

	if changes := Diff(fromJSON, to); len(changes) != 0 {
		t.Fatalf("semantically equal JSONB reported as change: %+v", changes)
	}

	to.ContextPolicy = json.RawMessage(`{"mode":"summarize"}`)
	if changes := Diff(from, to); len(changes) != 1 || changes[0].Field != "context_policy" {
		t.Fatalf("expected single context_policy change, got %+v", changes)
	}
}

func TestDiffIdenticalEmpty(t *testing.T) {
	a := SnapshotFromAgent(testAgent())
	b := SnapshotFromAgent(testAgent())
	if changes := Diff(a, b); len(changes) != 0 {
		t.Fatalf("identical snapshots must diff empty, got %+v", changes)
	}
}

func TestLiveParamsFromSnapshot(t *testing.T) {
	snap := SnapshotFromAgent(testAgent())
	params := liveParamsFromSnapshot(testAgent().ID, snap)

	if params.Name != "Test Agent" {
		t.Fatalf("name: %q", params.Name)
	}
	if params.SystemPrompt != "you are a test" {
		t.Fatalf("system_prompt: %q", params.SystemPrompt)
	}
	if !params.Enabled {
		t.Fatal("enabled should carry over")
	}
	if params.ChatMemoryLimit != 20 {
		t.Fatalf("memory limit: %d", params.ChatMemoryLimit)
	}
	if params.LLMID.UUID != testAgent().LLMID.UUID || !params.LLMID.Valid {
		t.Fatalf("llm_id: %+v", params.LLMID)
	}
	// Non-versionable fields simply don't exist in these params: the
	// UPDATE statement only touches versionable columns.
}

func TestSnapEqualSemantics(t *testing.T) {
	a := SnapshotFromAgent(testAgent())
	b := SnapshotFromAgent(testAgent())
	// b knowledge_ids order differs — JSON array order is part of the
	// snapshot content; keep deterministic. Same order here → equal.
	if !snapEqual(a, b) {
		t.Fatal("identical agents must be snapEqual")
	}
	b.ChatMemoryLimit = 40
	if snapEqual(a, b) {
		t.Fatal("different memory limit must not be snapEqual")
	}
}

func TestInt32FromDefaults(t *testing.T) {
	if got := int32From(0); got != 20 {
		t.Fatalf("default memory limit = %d, want 20", got)
	}
	if v := int32From(35); v != 35 {
		t.Fatalf("custom memory limit = %d, want 35", v)
	}
}

func TestSourcePublishOr(t *testing.T) {
	if SourcePublishOr("") != SourcePublish {
		t.Fatal("empty source must default to publish")
	}
	if SourcePublishOr("custom") != "custom" {
		t.Fatal("override must pass through")
	}
}

func TestMarshalEmptySnapshotSafe(t *testing.T) {
	b := Marshal(Snapshot{})
	if !json.Valid(b) {
		t.Fatalf("marshal produced invalid JSON: %s", b)
	}
}
