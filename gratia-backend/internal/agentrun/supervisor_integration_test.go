package agentrun

import (
	"context"
	"os"
	"strings"
	"testing"

	"gratia/internal/agents/memory"
	"gratia/internal/db"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSupervisorRunLiveDelegation(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@gratia-db:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	db.Pool = pool
	queries := db.New(pool)

	supervisorID := uuid.MustParse("56f7392d-d895-4ea6-a9ce-c8eff59cdee8")
	agent, err := queries.GetAgentByID(context.Background(), supervisorID)
	if err != nil {
		t.Skipf("get supervisor: %v (seed data required)", err)
	}

	sessionID := uuid.New()
	store := memory.NewSliceMessageStore(nil)
	_ = store.Append(context.Background(), sessionID, &schema.Message{
		Role:    schema.User,
		Content: "What specific Toyota Corolla maintenance info is in the Toyota agent knowledge base?",
	})

	result, err := Run(context.Background(), queries, agent, Options{
		SessionID: sessionID,
		Store:     store,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	t.Logf("called_agent=%q tool_calls=%d response_len=%d response=%q",
		result.CalledAgent, len(result.ToolCalls), len(result.Message.Content), result.Message.Content)
	if result.CalledAgent == "" {
		t.Fatal("expected supervisor to delegate to a sub-agent")
	}
	if result.CalledAgent != "call_agent_toyota" {
		t.Fatalf("expected Toyota sub-agent, got %q", result.CalledAgent)
	}
	if result.Message.Content == "" {
		t.Fatal("expected non-empty response from delegated sub-agent")
	}
}

func TestSupervisorRunLiveRoutesSofia(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@gratia-db:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	db.Pool = pool
	queries := db.New(pool)

	supervisorID := uuid.MustParse("56f7392d-d895-4ea6-a9ce-c8eff59cdee8")
	agent, err := queries.GetAgentByID(context.Background(), supervisorID)
	if err != nil {
		t.Skipf("get supervisor: %v (seed data required)", err)
	}

	sessionID := uuid.New()
	store := memory.NewSliceMessageStore(nil)
	_ = store.Append(context.Background(), sessionID, &schema.Message{
		Role:    schema.User,
		Content: "¿Qué es SofIA según tu knowledge base?",
	})

	result, err := Run(context.Background(), queries, agent, Options{
		SessionID: sessionID,
		Store:     store,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result.CalledAgent != "call_agent_sofia_open_agent" {
		t.Fatalf("expected Sofia sub-agent, got %q", result.CalledAgent)
	}
	if !strings.Contains(strings.ToLower(result.Message.Content), "sofia") {
		t.Fatalf("expected SofIA content, got: %q", result.Message.Content[:min(200, len(result.Message.Content))])
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
