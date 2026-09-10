package agents

import (
	"context"
	"strings"
	"testing"

	"gratia/internal/agents/memory"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type mockRetriever struct {
	docs []*schema.Document
}

func (m *mockRetriever) Retrieve(_ context.Context, _ string, _ ...retriever.Option) ([]*schema.Document, error) {
	return m.docs, nil
}

type mockChatModel struct {
	lastMsgs []*schema.Message
}

func (m *mockChatModel) Generate(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.lastMsgs = msgs
	return &schema.Message{Role: schema.Assistant, Content: "answer with context"}, nil
}

func (m *mockChatModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func (m *mockChatModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m *mockChatModel) BindTools(_ []*schema.ToolInfo) error { return nil }

func TestSupervisorWithoutLLM(t *testing.T) {
	sessionID := uuid.New()
	store := memory.NewSliceMessageStore([]*schema.Message{
		{Role: schema.User, Content: "hello"},
	})

	mockM := &mockChatModel{}
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "You are helpful.",
		MessageStore: store,
		ChatModel:    mockM,
	})

	out, err := graph.Invoke(context.Background(), SupervisorInput{
		SessionID: sessionID,
		UserQuery: "",
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if out.Message.Content != "answer with context" {
		t.Fatalf("unexpected response: %q", out.Message.Content)
	}
}

func TestBuildRAGGraphInjectsContext(t *testing.T) {
	mockR := &mockRetriever{
		docs: []*schema.Document{{Content: "GratiaMesh is a Go monolith for AI agents."}},
	}
	mockM := &mockChatModel{}

	ragFn := BuildRAGGraph(mockR, mockM)
	resp, err := ragFn(context.Background(), "GratiaMesh", []*schema.Message{
		{Role: schema.User, Content: "What is GratiaMesh?"},
	})
	if err != nil {
		t.Fatalf("rag: %v", err)
	}
	if resp.Content != "answer with context" {
		t.Fatalf("rag response: %q", resp.Content)
	}
	foundContext := false
	for _, msg := range mockM.lastMsgs {
		if msg.Role == schema.System && strings.Contains(msg.Content, "GratiaMesh is a Go monolith") {
			foundContext = true
		}
	}
	if !foundContext {
		t.Fatal("expected retrieved context in messages passed to model")
	}
}
