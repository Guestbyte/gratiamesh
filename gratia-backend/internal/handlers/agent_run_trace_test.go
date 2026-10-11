package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestGetAgentRunTraceRequiresRunOwnership(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	q := db.New(db.Pool)
	owner, err := q.CreateUser(ctx, db.CreateUserParams{Email: "trace-owner-" + uuid.NewString() + "@test.invalid", Name: "Trace Owner", PasswordHash: "test", Role: "user"})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{
		Indicator: "trace-agent-" + uuid.NewString()[:8], Name: "Trace Agent", AgentType: "leaf",
		SystemPrompt: pgtype.Text{String: "test", Valid: true}, Enabled: true,
		ChatMemoryLimit: 5, OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id=$1", owner.ID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id=$1", agent.ID)
	})
	run, err := q.CreateAgentRun(ctx, db.CreateAgentRunParams{AgentID: agent.ID, UserID: owner.ID, Status: "failed", Input: []byte(`{}`), Error: pgtype.Text{String: "upstream timeout", Valid: true}})
	if err != nil {
		t.Fatalf("create run: %v", err)
	}
	traceJSON, err := json.Marshal(map[string]any{
		"tools":          []map[string]any{{"name": "search", "args": `{"q":"term"}`, "result": "ok", "latency_ms": 17}},
		"knowledge_hits": []map[string]any{{"id": "kb-1", "chunks": 2, "best_score": 0.8, "via": "tool"}},
		"error_class":    "transient_timeout",
	})
	if err != nil {
		t.Fatalf("marshal trace: %v", err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO gratia.agent_run_traces (run_id, trace, error_class) VALUES ($1, $2::jsonb, $3)`, run.ID, string(traceJSON), "transient_timeout"); err != nil {
		t.Fatalf("insert trace: %v", err)
	}

	router := chi.NewRouter()
	router.Get("/api/v1/agent-runs/{id}/trace", GetAgentRunTrace)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/agent-runs/"+run.ID.String()+"/trace", nil)
	request = request.WithContext(auth.ContextWithUserID(request.Context(), owner.ID))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("owner status = %d, body=%s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store for private run trace", got)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode trace response: %v", err)
	}
	var gotTrace map[string]any
	if err := json.Unmarshal(body["trace"], &gotTrace); err != nil {
		t.Fatalf("decode trace: %v", err)
	}
	if gotTrace["error_class"] != "transient_timeout" {
		t.Fatalf("trace error_class = %v", gotTrace["error_class"])
	}

	other, err := q.CreateUser(ctx, db.CreateUserParams{Email: "trace-other-" + uuid.NewString() + "@test.invalid", Name: "Other", PasswordHash: "test", Role: "user"})
	if err != nil {
		t.Fatalf("create other user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id=$1", other.ID) })
	request = httptest.NewRequest(http.MethodGet, "/api/v1/agent-runs/"+run.ID.String()+"/trace", nil)
	request = request.WithContext(auth.ContextWithUserID(request.Context(), other.ID))
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-owner status = %d, want %d", response.Code, http.StatusForbidden)
	}
}
