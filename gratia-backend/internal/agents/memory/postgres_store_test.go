//go:build integration

package memory

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresMessageStore(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}

	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	// Register pool close FIRST so it runs LAST (LIFO) — after all delete cleanups
	// below. Using `defer pool.Close()` here would close the pool before t.Cleanup
	// callbacks execute, silently breaking row deletion and leaving orphan fixtures.
	t.Cleanup(func() { pool.Close() })

	ctx := context.Background()
	queries := db.New(pool)

	uniqueSuffix := uuid.New().String()[:8]
	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        "mem-test-" + uniqueSuffix + "@example.com",
		Name:         "Memory Test",
		PasswordHash: "$argon2id$v=19$m=65536,t=1,p=4$test$hash",
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		if err := queries.DeleteUser(context.Background(), user.ID); err != nil {
			t.Logf("cleanup DeleteUser(%s): %v", user.ID, err)
		}
	})

	llm, err := queries.CreateLLM(ctx, db.CreateLLMParams{
		Name:      "mem-llm-" + uniqueSuffix,
		Provider:  "openai",
		ModelName: "gpt-4o",
		Enabled:   true,
	})
	if err != nil {
		t.Fatalf("create llm: %v", err)
	}
	t.Cleanup(func() {
		if err := queries.DeleteLLM(context.Background(), llm.ID); err != nil {
			t.Logf("cleanup DeleteLLM(%s): %v", llm.ID, err)
		}
	})

	agent, err := queries.CreateAgent(ctx, db.CreateAgentParams{
		Indicator:           "mem-agent-" + uniqueSuffix,
		Name:                "Memory Agent",
		AgentType:           "leaf",
		LLMID:               uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt:        pgtype.Text{String: "You are a test agent.", Valid: true},
		Enabled:             true,
		KnowledgeIds:        []uuid.UUID{},
		ChatMemoryLimit:     10,
		OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	t.Cleanup(func() {
		if err := queries.DeleteAgent(context.Background(), agent.ID); err != nil {
			t.Logf("cleanup DeleteAgent(%s): %v", agent.ID, err)
		}
	})

	session, err := queries.CreateChatSession(ctx, db.CreateChatSessionParams{
		UserID:   user.ID,
		AgentID:  uuid.NullUUID{UUID: agent.ID, Valid: true},
		Title:    pgtype.Text{String: "Test Session", Valid: true},
		Metadata: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	t.Cleanup(func() {
		if err := queries.DeleteChatSession(context.Background(), session.ID); err != nil {
			t.Logf("cleanup DeleteChatSession(%s): %v", session.ID, err)
		}
	})

	store := NewPostgresMessageStore(queries)

	// Append messages
	msgs := []*schema.Message{
		{Role: schema.User, Content: "Hello"},
		{Role: schema.Assistant, Content: "Hi there"},
		{Role: schema.User, Content: "How are you?"},
	}

	for _, msg := range msgs {
		if err := store.Append(ctx, session.ID, msg); err != nil {
			t.Fatalf("append message: %v", err)
		}
	}

	// Retrieve messages
	retrieved, err := store.GetMessages(ctx, session.ID, 10)
	if err != nil {
		t.Fatalf("get messages: %v", err)
	}
	if len(retrieved) != len(msgs) {
		t.Fatalf("expected %d messages, got %d", len(msgs), len(retrieved))
	}

	// Verify order
	for i, msg := range retrieved {
		expected := msgs[i]
		if msg.Role != expected.Role {
			t.Fatalf("msg[%d]: expected role %s, got %s", i, expected.Role, msg.Role)
		}
		if msg.Content != expected.Content {
			t.Fatalf("msg[%d]: expected content %q, got %q", i, expected.Content, msg.Content)
		}
	}

	// Verify sliding window keeps the newest messages
	limited, err := store.GetMessages(ctx, session.ID, 2)
	if err != nil {
		t.Fatalf("get limited messages: %v", err)
	}
	if len(limited) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(limited))
	}
	if limited[0].Content != "Hi there" {
		t.Fatalf("expected first limited message 'Hi there', got %s", limited[0].Content)
	}
	if limited[1].Content != "How are you?" {
		t.Fatalf("expected second limited message 'How are you?', got %s", limited[1].Content)
	}
}
