package handlers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/llmmock"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func responsesRequest(method, path string, body io.Reader, userID uuid.UUID) *http.Request {
	r := httptest.NewRequest(method, path, body)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if userID != uuid.Nil {
		r = r.WithContext(auth.ContextWithUserID(r.Context(), userID))
	}
	return r
}

func responsesChiRequest(method, path, id string, body io.Reader, userID uuid.UUID) *http.Request {
	r := responsesRequest(method, path, body, userID)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func withMockBifrost(t *testing.T, opts ...llmmock.Option) *llmmock.Server {
	t.Helper()
	s := llmmock.NewServer(opts...)
	t.Cleanup(s.Close)
	t.Setenv("BIFROST_BASE_URL", s.URL)
	return s
}

func initResponsesDB(t *testing.T) {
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
	db.Pool = pool
	t.Cleanup(func() { pool.Close() })
}

func testUserID(t *testing.T) uuid.UUID {
	t.Helper()
	initResponsesDB(t)
	user, err := db.New(db.Pool).GetUserByEmail(context.Background(), "root")
	if err != nil {
		t.Fatalf("get root user: %v", err)
	}
	return user.ID
}

func createTestLLM(t *testing.T, queries *db.Queries, suffix string) db.GratiaLLM {
	t.Helper()
	// Secrets live on provider credentials; ensure one exists for "openai".
	credName := "openai-test-cred"
	if _, err := queries.GetLLMProviderByName(context.Background(), credName); err != nil {
		if _, cerr := queries.CreateLLMProvider(context.Background(), db.CreateLLMProviderParams{
			Name:     credName,
			Kind:     "openai",
			Config:   []byte("{}"),
			Enabled:  true,
			Upstream: "bifrost",
			APIKey:   pgtype.Text{String: "sk-test", Valid: true},
		}); cerr != nil {
			t.Fatalf("create provider credential: %v", cerr)
		}
	}
	llm, err := queries.CreateLLM(context.Background(), db.CreateLLMParams{
		Name:      "resp-test-" + suffix,
		Provider:  credName,
		ModelName: "gpt-4o-mini",
		Enabled:   true,
	})
	if err != nil {
		t.Fatalf("create llm: %v", err)
	}
	cleanupLLM(t, queries, llm.ID)
	return llm
}

func createTestAgent(t *testing.T, queries *db.Queries, llmID uuid.UUID, indicator string) db.GratiaAgent {
	t.Helper()
	agent, err := queries.CreateAgent(context.Background(), db.CreateAgentParams{
		Indicator:       indicator,
		Name:            "Resp Test " + indicator,
		AgentType:       "leaf",
		LLMID:           uuid.NullUUID{UUID: llmID, Valid: true},
		Enabled:         true,
		ChatMemoryLimit: 20,
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	cleanupAgent(t, queries, agent.ID)
	return agent
}
