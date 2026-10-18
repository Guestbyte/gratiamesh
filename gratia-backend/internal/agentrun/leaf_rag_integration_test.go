//go:build integration

package agentrun

import (
	"context"
	"os"
	"strings"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/agents/memory"
	"gratia/internal/db"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type captureChatModel struct {
	msgs []*schema.Message
}

func (c *captureChatModel) Generate(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	c.msgs = msgs
	return &schema.Message{Role: schema.Assistant, Content: "ok"}, nil
}

func (c *captureChatModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func (c *captureChatModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return c, nil
}

func (c *captureChatModel) BindTools(_ []*schema.ToolInfo) error { return nil }

func TestRunLeafInjectsRetrievedContext(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("connect: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("ping: %v", err)
	}
	defer pool.Close()
	db.Pool = pool
	queries := db.New(pool)

	agentsList, err := queries.ListAgents(context.Background(), db.ListAgentsParams{Limit: 50, Offset: 0})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var agent db.GratiaAgent
	for _, a := range agentsList {
		if len(a.KnowledgeIds) > 0 {
			agent = a
			break
		}
	}
	if agent.ID == uuid.Nil {
		t.Skip("no agent with knowledge")
	}

	ret, err := BuildRetriever(context.Background(), queries, agent)
	if err != nil || ret == nil {
		t.Fatalf("retriever: %v", err)
	}

	sessionID := uuid.New()
	store := memory.NewSliceMessageStore([]*schema.Message{
		{Role: schema.User, Content: "file attachment features"},
	})

	capture := &captureChatModel{}
	graph := agents.NewSupervisorGraph(agents.SupervisorConfig{
		AgentID:      agent.ID,
		SystemPrompt: "Answer from context.",
		MessageStore: store,
		Retriever:    ret,
		ChatModel:    capture,
	})

	_, err = graph.Invoke(context.Background(), agents.SupervisorInput{
		SessionID: sessionID,
		UserQuery: "",
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}

	found := false
	for _, m := range capture.msgs {
		if m.Role == schema.System && strings.Contains(m.Content, "Retrieved context") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected Retrieved context in model messages, got %d msgs", len(capture.msgs))
	}
}
