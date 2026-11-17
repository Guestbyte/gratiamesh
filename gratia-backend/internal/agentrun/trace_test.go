package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestBuildRunTraceJSONClassifiesErrors(t *testing.T) {
	payload, err := buildRunTraceJSON(nil, nil, errors.New("upstream request timeout"))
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
	}}, nil, nil)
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

	payload, err := buildRunTraceJSON(hits, []agents.KnowledgeHit{{ID: "k-1", Chunks: 2, BestScore: 0.8, Via: agents.KnowledgeViaTool}}, nil)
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
	if err := persistRunTrace(ctx, run.ID, tools, []agents.KnowledgeHit{{ID: "kb-1", Chunks: 2, Via: agents.KnowledgeViaTool}}, errors.New("upstream request timeout")); err != nil {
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
