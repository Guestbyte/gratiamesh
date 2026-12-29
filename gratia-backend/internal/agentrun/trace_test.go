package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/runstep"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestBuildRunTraceJSONClassifiesErrors(t *testing.T) {
	payload, err := buildRunTraceJSON(nil, nil, errors.New("upstream request timeout"), TraceMeta{})
	if err != nil {
		t.Fatalf("build trace: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatalf("decode trace: %v", err)
	}
	if got["error_class"] != "transient_timeout" {
		t.Fatalf("error_class = %v, want transient_timeout", got["error_class"])
	}
}

func TestBuildRunTraceJSONMarksDoomLoop(t *testing.T) {
	payload, err := buildRunTraceJSON([]agents.ToolExecutionHit{{
		Name:   "add",
		Args:   `{"a":1}`,
		Result: "[gratia:doom_loop] Loop detected: tool \"add\" was called 3 times",
	}}, nil, nil, TraceMeta{})
	if err != nil {
		t.Fatalf("build trace: %v", err)
	}
	var got persistedRunTrace
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatalf("decode trace: %v", err)
	}
	if !got.DoomLoop {
		t.Fatalf("doom_loop = false, want true")
	}
}

func TestBuildRunTraceJSONBoundsAndRedactsSecrets(t *testing.T) {
	args := `{"query":"lookup","api_key":"sk-private-value"}`
	result := `{"authorization":"Bearer private-token","ok":true}`
	hits := make([]agents.ToolExecutionHit, 100)
	for i := range hits {
		hits[i] = agents.ToolExecutionHit{
			Name:      "search",
			Args:      args + strings.Repeat("x", 4000),
			Result:    result + strings.Repeat("y", 4000),
			LatencyMS: 17,
		}
	}

	ok := false
	payload, err := buildRunTraceJSON(hits, []agents.KnowledgeHit{{ID: "k-1", Chunks: 2, BestScore: 0.8, Via: agents.KnowledgeViaTool}}, nil, TraceMeta{
		Citations: []agents.CitationHit{{
			ChunkID: "c1", KnowledgeID: "k-1", Score: 0.91, DocumentID: "d1", FileName: "note.txt", Via: agents.KnowledgeViaTool,
			Snippet: "CLINICAL SECRET TEXT that must not persist",
		}},
		GuardrailKind: "output_schema",
		SchemaOK:      &ok,
		SchemaError:   "answer is not valid JSON",
		AgentVersion:  3,
		PromptHash:    "abc123",
	})
	if err != nil {
		t.Fatalf("build trace: %v", err)
	}
	if len(payload) > maxRunTraceBytes {
		t.Fatalf("trace is %d bytes, limit is %d", len(payload), maxRunTraceBytes)
	}
	if strings.Contains(string(payload), "sk-private-value") || strings.Contains(string(payload), "private-token") {
		t.Fatalf("trace leaked a secret: %s", payload)
	}

	var got struct {
		Tools []struct {
			Name      string `json:"name"`
			Args      string `json:"args"`
			Result    string `json:"result"`
			LatencyMS int64  `json:"latency_ms"`
		} `json:"tools"`
		KnowledgeHits []agents.KnowledgeHit `json:"knowledge_hits"`
	}
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatalf("decode trace: %v", err)
	}
	if len(got.Tools) == 0 || len(got.Tools) > maxRunTraceTools {
		t.Fatalf("persisted tools count = %d; want 1..%d", len(got.Tools), maxRunTraceTools)
	}
	if got.Tools[0].LatencyMS != 17 {
		t.Fatalf("tool latency = %d, want 17ms", got.Tools[0].LatencyMS)
	}
	if len(got.KnowledgeHits) != 1 || got.KnowledgeHits[0].ID != "k-1" {
		t.Fatalf("knowledge hits = %#v, want the recorded collection", got.KnowledgeHits)
	}
	var full persistedRunTrace
	if err := json.Unmarshal(payload, &full); err != nil {
		t.Fatalf("decode full: %v", err)
	}
	if len(full.Citations) != 1 || full.Citations[0].ChunkID != "c1" || full.Citations[0].Score != 0.91 {
		t.Fatalf("citations = %#v", full.Citations)
	}
	if full.Citations[0].Snippet == "" {
		t.Fatalf("expected truncated citation snippet, got empty")
	}
	if strings.Contains(full.Citations[0].Snippet, "api_key") {
		t.Fatalf("snippet should still be secret-redacted: %q", full.Citations[0].Snippet)
	}
	if full.PromptHash != "abc123" || full.AgentVersion != 3 || full.GuardrailKind != "output_schema" {
		t.Fatalf("meta = %#v", full)
	}
	if full.SchemaOK == nil || *full.SchemaOK {
		t.Fatalf("schema_ok = %#v, want false", full.SchemaOK)
	}
}

func TestPersistRunTraceStoresBoundedRedactedTrace(t *testing.T) {
	pool := testDBPool(t)
	previousPool := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = previousPool })
	ctx := context.Background()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	q := db.New(pool)
	owner, err := q.CreateUser(ctx, db.CreateUserParams{Email: "run-trace-" + strings.ReplaceAll(t.Name(), "/", "-") + "@test.invalid", Name: "Trace Owner", PasswordHash: "test", Role: "user"})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{
		Indicator: "run-trace-" + strings.ReplaceAll(t.Name(), "/", "-"), Name: "Trace Agent", AgentType: "leaf",
		SystemPrompt: pgtype.Text{String: "test", Valid: true}, Enabled: true, ChatMemoryLimit: 5, OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		_, _ = pool.Exec(ctx, "DELETE FROM gratia.users WHERE id=$1", owner.ID)
		t.Fatalf("create agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id=$1", owner.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id=$1", agent.ID)
	})
	run, err := q.CreateAgentRun(ctx, db.CreateAgentRunParams{AgentID: agent.ID, UserID: owner.ID, Status: "failed", Input: []byte(`{}`)})
	if err != nil {
		t.Fatalf("create run: %v", err)
	}
	tools := []agents.ToolExecutionHit{{Name: "search", Args: `{"api_key":"secret-value"}`, Result: "timeout", LatencyMS: 17}}
	if err := persistRunTrace(ctx, run.ID, tools, []agents.KnowledgeHit{{ID: "kb-1", Chunks: 2, Via: agents.KnowledgeViaTool}}, errors.New("upstream request timeout"), TraceMeta{PromptHash: "deadbeef", AgentVersion: 1}); err != nil {
		t.Fatalf("persist trace: %v", err)
	}
	var payload []byte
	var errorClass string
	if err := pool.QueryRow(ctx, "SELECT trace, error_class FROM gratia.agent_run_traces WHERE run_id=$1", run.ID).Scan(&payload, &errorClass); err != nil {
		t.Fatalf("load trace: %v", err)
	}
	if errorClass != "transient_timeout" {
		t.Fatalf("error_class = %q, want transient_timeout", errorClass)
	}
	if strings.Contains(string(payload), "secret-value") {
		t.Fatalf("persisted trace leaked a secret: %s", payload)
	}
	var stored persistedRunTrace
	if err := json.Unmarshal(payload, &stored); err != nil {
		t.Fatalf("decode stored trace: %v", err)
	}
	if len(stored.Tools) != 1 || stored.Tools[0].LatencyMS != 17 || len(stored.KnowledgeHits) != 1 {
		t.Fatalf("stored trace = %#v, want one tool and one knowledge hit", stored)
	}
}

// A run parked twice for HITL and resumed twice must end with every tool call
// (before each pause, each approved tool, and after each resume) in order.
func TestHITLResumeKeepsTraceToolsAcrossParks(t *testing.T) {
	pool := testDBPool(t)
	previousPool := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = previousPool })
	ctx := context.Background()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	q := db.New(pool)
	suffix := strings.ReplaceAll(t.Name(), "/", "-")
	owner, err := q.CreateUser(ctx, db.CreateUserParams{Email: "hitl-trace-" + suffix + "@test.invalid", Name: "Trace Owner", PasswordHash: "test", Role: "user"})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{
		Indicator: "hitl-trace-" + suffix, Name: "HITL Trace Agent", AgentType: "leaf",
		SystemPrompt: pgtype.Text{String: "test", Valid: true}, Enabled: true, ChatMemoryLimit: 5, OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		_, _ = pool.Exec(ctx, "DELETE FROM gratia.users WHERE id=$1", owner.ID)
		t.Fatalf("create agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id=$1", owner.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id=$1", agent.ID)
	})
	run, err := q.CreateAgentRun(ctx, db.CreateAgentRunParams{AgentID: agent.ID, UserID: owner.ID, Status: "running", Input: []byte(`{}`)})
	if err != nil {
		t.Fatalf("create run: %v", err)
	}
	hit := func(name string) []agents.ToolExecutionHit { return []agents.ToolExecutionHit{{Name: name}} }
	step := func(tool string) TraceMeta {
		return TraceMeta{ExecutionSteps: []runstep.Step{{Seq: 1, Kind: "tool_end", Tool: tool}}}
	}

	// Segment 1: tools before the first pause, then park.
	if err := persistRunTraceSegment(ctx, run.ID, hit("list_files"), nil, nil, step("list_files")); err != nil {
		t.Fatalf("park 1: %v", err)
	}
	// Resume 1: approved tool + later tools, then park again.
	if err := persistRunTraceSegment(ctx, run.ID, append(hit("sandbox_write_file"), hit("sandbox_exec")...), nil, nil, step("sandbox_exec")); err != nil {
		t.Fatalf("park 2: %v", err)
	}
	// Resume 2: approved tool + tools until completion.
	if err := persistRunTraceSegment(ctx, run.ID, append(hit("sandbox_publish_artifact"), hit("sandbox_read_file")...), nil, nil, step("sandbox_read_file")); err != nil {
		t.Fatalf("complete: %v", err)
	}

	var payload []byte
	if err := pool.QueryRow(ctx, "SELECT trace FROM gratia.agent_run_traces WHERE run_id=$1", run.ID).Scan(&payload); err != nil {
		t.Fatalf("load trace: %v", err)
	}
	var stored persistedRunTrace
	if err := json.Unmarshal(payload, &stored); err != nil {
		t.Fatalf("decode stored trace: %v", err)
	}
	want := []string{"list_files", "sandbox_write_file", "sandbox_exec", "sandbox_publish_artifact", "sandbox_read_file"}
	var got []string
	for _, tl := range stored.Tools {
		got = append(got, tl.Name)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("trace.tools = %v, want %v", got, want)
	}
	if len(stored.ExecutionSteps) != 3 || stored.ExecutionSteps[2].Seq != 3 || stored.ExecutionSteps[0].Tool != "list_files" {
		t.Fatalf("execution_steps = %#v, want 3 merged steps in order", stored.ExecutionSteps)
	}

	// A failure after a resume goes through markRunFailed and must keep earlier segments too.
	if hitl, err := runHasHITL(ctx, run.ID); err != nil || hitl {
		t.Fatalf("runHasHITL before request = %v, %v; want false", hitl, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO gratia.hitl_requests (agent_id, run_id, tool_name, risk_tier, expires_at) VALUES ($1, $2, 'sandbox_write_file', 'write', now() + interval '1 hour')`, agent.ID, run.ID); err != nil {
		t.Fatalf("insert hitl request: %v", err)
	}
	if hitl, err := runHasHITL(ctx, run.ID); err != nil || !hitl {
		t.Fatalf("runHasHITL after request = %v, %v; want true", hitl, err)
	}
	if err := markRunFailed(ctx, q, run.ID, AsyncRunInput{}, errors.New("boom"), Result{ToolExecutions: hit("final_tool")}); err != nil && err.Error() != "boom" {
		t.Fatalf("mark failed: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT trace FROM gratia.agent_run_traces WHERE run_id=$1", run.ID).Scan(&payload); err != nil {
		t.Fatalf("reload trace: %v", err)
	}
	if err := json.Unmarshal(payload, &stored); err != nil {
		t.Fatalf("decode stored trace: %v", err)
	}
	if len(stored.Tools) != 6 || stored.Tools[0].Name != "list_files" || stored.Tools[5].Name != "final_tool" {
		t.Fatalf("trace.tools after failure = %#v, want earlier segments plus final_tool", stored.Tools)
	}
}

func TestEvidenceJSON_IncludesToolsCitationsAndRedactsSecrets(t *testing.T) {
	result := Result{
		ToolExecutions: []agents.ToolExecutionHit{{
			Name:      "lookup_definition",
			Args:      `{"term":"margen","api_key":"sk-secret-123"}`,
			Result:    `{"ok":true,"token":"Bearer supersecret.jwt.token"}`,
			LatencyMS: 14,
		}},
		KnowledgeHits: []agents.KnowledgeHit{{
			ID:        "kb-1",
			Chunks:    3,
			BestScore: 0.87,
		}},
		Citations: []agents.CitationHit{{
			ChunkID:  "c-1",
			FileName: "politica.pdf",
			Snippet:  "El margen bruto se calcula con password=mysecretpass",
		}},
		QuoteClaims: []guardrails.QuoteClaim{{
			Quote:    "Authorization: Bearer topsecretvalue",
			Verified: true,
		}},
	}
	raw, err := EvidenceJSON(result)
	if err != nil {
		t.Fatalf("EvidenceJSON: %v", err)
	}
	s := string(raw)
	if strings.Contains(s, "sk-secret-123") || strings.Contains(s, "supersecret.jwt.token") ||
		strings.Contains(s, "mysecretpass") || strings.Contains(s, "topsecretvalue") {
		t.Fatalf("secret leaked in evidence: %s", s)
	}
	if !strings.Contains(s, "lookup_definition") || !strings.Contains(s, "politica.pdf") || !strings.Contains(s, "[REDACTED]") {
		t.Fatalf("missing expected evidence fields: %s", s)
	}

	// Oversized trace must stay <= 60 KB.
	bigTools := make([]agents.ToolExecutionHit, 0, 50)
	bigText := strings.Repeat("x", 3000)
	for i := 0; i < 50; i++ {
		bigTools = append(bigTools, agents.ToolExecutionHit{
			Name:   "tool",
			Args:   bigText,
			Result: bigText,
		})
	}
	bounded, err := EvidenceJSON(Result{ToolExecutions: bigTools})
	if err != nil {
		t.Fatalf("EvidenceJSON oversized: %v", err)
	}
	if len(bounded) > maxRunTraceBytes {
		t.Fatalf("evidence size=%d exceeds max=%d", len(bounded), maxRunTraceBytes)
	}
}
