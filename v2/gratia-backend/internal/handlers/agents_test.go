package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTestPool(t *testing.T) *pgxpool.Pool {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable\u0026search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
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
	req := CreateAgentRequest{
		Indicator:       "create-agent-" + uuid.New().String()[:8],
		Name:            "Created Agent",
		AgentType:       "simple_chat",
		LLMID:           llm.ID.String(),
		Description:     "Test agent for QA",
		SystemPrompt:    "You help with testing.",
		Temperature:     &temp,
		Enabled:         true,
		ChatMemoryLimit: 20,
	}
	body, _ := json.Marshal(req)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/agents", bytes.NewReader(body))

	newAgentRouter().ServeHTTP(w, r)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var agent db.GratiaAgent
	if err := json.Unmarshal(w.Body.Bytes(), &agent); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if agent.Name != "Created Agent" {
		t.Fatalf("expected 'Created Agent', got %s", agent.Name)
	}
	if !agent.Description.Valid || agent.Description.String != "Test agent for QA" {
		t.Fatalf("expected description, got %+v", agent.Description)
	}
	if !agent.Temperature.Valid || agent.Temperature.Float64 != 0.3 {
		t.Fatalf("expected temperature 0.3, got %+v", agent.Temperature)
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
		Indicator:       "get-agent-" + uuid.New().String()[:8],
		Name:            "Agent to Get",
		AgentType:       "simple_chat",
		LLMID:           uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt:    pgtype.Text{String: "test", Valid: true},
		Enabled:         true,
		ChatMemoryLimit: 5,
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

	var result db.GratiaAgent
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
		Indicator:       "del-agent-" + uuid.New().String()[:8],
		Name:            "To Delete",
		AgentType:       "simple_chat",
		LLMID:           uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt:    pgtype.Text{String: "", Valid: false},
		Enabled:         true,
		ChatMemoryLimit: 10,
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
		Indicator:       "upd-agent-" + uuid.New().String()[:8],
		Name:            "Old Name",
		AgentType:       "simple_chat",
		LLMID:           uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt:    pgtype.Text{String: "old", Valid: true},
		Enabled:         true,
		ChatMemoryLimit: 10,
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	cleanupAgent(t, queries, agent.ID)

	upd := UpdateAgentRequest{
		Name:            "Updated Name",
		AgentType:       "rag",
		SystemPrompt:    "new prompt",
		Enabled:         false,
		ChatMemoryLimit: 50,
	}
	body, _ := json.Marshal(upd)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPut, "/api/v1/agents/"+agent.ID.String(), bytes.NewReader(body))

	newAgentRouter().ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var result db.GratiaAgent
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

func TestListAgents(t *testing.T) {
	initDB(t)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/agents", nil)

	newAgentRouter().ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var agents []db.GratiaAgent
	if err := json.Unmarshal(w.Body.Bytes(), &agents); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if agents == nil {
		t.Fatalf("expected non-nil agents list")
	}
}
