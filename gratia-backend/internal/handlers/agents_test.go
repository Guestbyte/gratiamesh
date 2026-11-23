package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia,public"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("postgres unavailable: %v", err)
	}
	// Registered first → runs last (LIFO), after any row cleanups so deletes can
	// still use the pool. Replacing this with `defer` would close the pool before
	// t.Cleanup callbacks execute and silently leak rows.
	t.Cleanup(func() { pool.Close() })
	return pool
}

func initDB(t *testing.T) {
	pool := setupTestPool(t)
	db.Pool = pool
}

func cleanupLLM(t *testing.T, queries *db.Queries, id uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		if err := queries.DeleteLLM(context.Background(), id); err != nil {
			t.Logf("cleanup DeleteLLM(%s): %v", id, err)
		}
	})
}

func cleanupAgent(t *testing.T, queries *db.Queries, id uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		if err := queries.DeleteAgent(context.Background(), id); err != nil {
			t.Logf("cleanup DeleteAgent(%s): %v", id, err)
		}
	})
}

func newAgentRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Route("/api/v1/agents", func(ar chi.Router) {
		ar.Get("/", ListAgents)
		ar.Post("/", CreateAgent)
		ar.Get("/{id}", GetAgent)
		ar.Put("/{id}", UpdateAgent)
		ar.Delete("/{id}", DeleteAgent)
	})
	return r
}

func TestCreateAgent(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)

	llm, err := queries.CreateLLM(context.Background(), db.CreateLLMParams{
		Name: "create-llm-" + uuid.New().String()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create llm: %v", err)
	}
	cleanupLLM(t, queries, llm.ID)

	temp := 0.3
	effort := "high"
	body, _ := json.Marshal(map[string]any{
		"name":              "Created Agent",
		"agent_type":        "leaf",
		"llm_id":            llm.ID.String(),
		"description":       "Test agent for QA",
		"system_prompt":     "You help with testing.",
		"temperature":       temp,
		"reasoning_effort":  effort,
		"enabled":           true,
		"chat_memory_limit": 20,
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/agents", bytes.NewReader(body))

	newAgentRouter().ServeHTTP(w, r)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var agent agentResponse
	if err := json.Unmarshal(w.Body.Bytes(), &agent); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if agent.Name != "Created Agent" {
		t.Fatalf("expected 'Created Agent', got %s", agent.Name)
	}
	if agent.Indicator != "created-agent" {
		t.Fatalf("expected auto indicator created-agent, got %q", agent.Indicator)
	}
	if agent.AgentType != "leaf" {
		t.Fatalf("expected leaf type, got %q", agent.AgentType)
	}
	if !agent.Description.Valid || agent.Description.String != "Test agent for QA" {
		t.Fatalf("expected description, got %+v", agent.Description)
	}
	if !agent.Temperature.Valid || agent.Temperature.Float64 != 0.3 {
		t.Fatalf("expected temperature 0.3, got %+v", agent.Temperature)
	}
	if !agent.ReasoningEffort.Valid || agent.ReasoningEffort.String != "high" {
		t.Fatalf("expected reasoning_effort high, got %+v", agent.ReasoningEffort)
	}
	cleanupAgent(t, queries, agent.ID)
}

func TestGetAgent(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)

	llm, err := queries.CreateLLM(context.Background(), db.CreateLLMParams{
		Name: "get-llm-" + uuid.New().String()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create llm: %v", err)
	}
	cleanupLLM(t, queries, llm.ID)

	agent, err := queries.CreateAgent(context.Background(), db.CreateAgentParams{
		Indicator:           "get-agent-" + uuid.New().String()[:8],
		Name:                "Agent to Get",
		AgentType:           "leaf",
		LLMID:               uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt:        pgtype.Text{String: "test", Valid: true},
		Enabled:             true,
		ChatMemoryLimit:     5,
		OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	cleanupAgent(t, queries, agent.ID)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+agent.ID.String(), nil)

	newAgentRouter().ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var result agentResponse
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.ID != agent.ID {
		t.Fatalf("expected id %s, got %s", agent.ID, result.ID)
	}
}

func TestDeleteAgent(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)

	llm, err := queries.CreateLLM(context.Background(), db.CreateLLMParams{
		Name: "del-llm-" + uuid.New().String()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create llm: %v", err)
	}
	cleanupLLM(t, queries, llm.ID)

	agent, err := queries.CreateAgent(context.Background(), db.CreateAgentParams{
		Indicator:           "del-agent-" + uuid.New().String()[:8],
		Name:                "To Delete",
		AgentType:           "leaf",
		LLMID:               uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt:        pgtype.Text{String: "", Valid: false},
		Enabled:             true,
		ChatMemoryLimit:     10,
		OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodDelete, "/api/v1/agents/"+agent.ID.String(), nil)

	newAgentRouter().ServeHTTP(w, r)

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}

	_, err = queries.GetAgentByID(context.Background(), agent.ID)
	if err == nil {
		t.Fatalf("expected not found after delete")
	}
}

func TestUpdateAgent(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)

	llm, err := queries.CreateLLM(context.Background(), db.CreateLLMParams{
		Name: "upd-llm-" + uuid.New().String()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create llm: %v", err)
	}
	cleanupLLM(t, queries, llm.ID)

	agent, err := queries.CreateAgent(context.Background(), db.CreateAgentParams{
		Indicator:           "upd-agent-" + uuid.New().String()[:8],
		Name:                "Old Name",
		AgentType:           "leaf",
		LLMID:               uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt:        pgtype.Text{String: "old", Valid: true},
		Enabled:             true,
		ChatMemoryLimit:     10,
		OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	cleanupAgent(t, queries, agent.ID)

	upd := map[string]any{
		"name":              "Updated Name",
		"agent_type":        "leaf",
		"system_prompt":     "new prompt",
		"enabled":           false,
		"chat_memory_limit": 50,
		"orchestration_config": map[string]any{
			"children": []string{},
			"steps":    []string{},
		},
	}
	body, _ := json.Marshal(upd)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPut, "/api/v1/agents/"+agent.ID.String(), bytes.NewReader(body))

	newAgentRouter().ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var result agentResponse
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Name != "Updated Name" {
		t.Fatalf("expected 'Updated Name', got %s", result.Name)
	}
	if result.Enabled {
		t.Fatalf("expected enabled=false")
	}
}

func TestAgentResponseOrchestrationJSON(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)

	llm, err := queries.CreateLLM(context.Background(), db.CreateLLMParams{
		Name: "orch-llm-" + uuid.New().String()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create llm: %v", err)
	}
	cleanupLLM(t, queries, llm.ID)

	child, err := queries.CreateAgent(context.Background(), db.CreateAgentParams{
		Indicator:           "child-" + uuid.New().String()[:8],
		Name:                "Child Agent",
		AgentType:           "leaf",
		LLMID:               uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt:        pgtype.Text{String: "child", Valid: true},
		Enabled:             true,
		ChatMemoryLimit:     10,
		OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	cleanupAgent(t, queries, child.ID)

	supervisor, err := queries.CreateAgent(context.Background(), db.CreateAgentParams{
		Indicator:           "sup-" + uuid.New().String()[:8],
		Name:                "Supervisor",
		AgentType:           "supervisor",
		LLMID:               uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt:        pgtype.Text{String: "supervise", Valid: true},
		Enabled:             true,
		ChatMemoryLimit:     10,
		OrchestrationConfig: []byte(`{"children":["` + child.ID.String() + `"]}`),
	})
	if err != nil {
		t.Fatalf("create supervisor: %v", err)
	}
	cleanupAgent(t, queries, supervisor.ID)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+supervisor.ID.String(), nil)
	newAgentRouter().ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	orchRaw, ok := raw["orchestrationConfig"]
	if !ok {
		t.Fatalf("missing orchestrationConfig in response: %s", w.Body.String())
	}
	if orchRaw[0] == '"' {
		t.Fatalf("orchestrationConfig must be JSON object, got string: %s", string(orchRaw))
	}
	var orch struct {
		Children []string `json:"children"`
	}
	if err := json.Unmarshal(orchRaw, &orch); err != nil {
		t.Fatalf("decode orchestrationConfig: %v", err)
	}
	if len(orch.Children) != 1 || orch.Children[0] != child.ID.String() {
		t.Fatalf("expected child %s in children, got %+v", child.ID, orch.Children)
	}
}

func TestListAgents(t *testing.T) {
	initDB(t)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/agents", nil)

	newAgentRouter().ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var agents []agentResponse
	if err := json.Unmarshal(w.Body.Bytes(), &agents); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if agents == nil {
		t.Fatalf("expected non-nil agents list")
	}
}
