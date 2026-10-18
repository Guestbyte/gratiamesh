package agents

import (
	"context"
	"testing"

	"gratia/internal/agents/memory"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type delegateMockModel struct {
	toolCallName string
}

func (m *delegateMockModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return &schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{
			ID:   "call_1",
			Type: "function",
			Function: schema.FunctionCall{
				Name:      m.toolCallName,
				Arguments: `{"query":"What is in the Toyota knowledge base?"}`,
			},
		}},
	}, nil
}

func (m *delegateMockModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func (m *delegateMockModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m *delegateMockModel) BindTools(_ []*schema.ToolInfo) error { return nil }

func TestSupervisorDelegatesToSubAgent(t *testing.T) {
	toolName := "call_agent_toyota"
	called := false
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "Delegate to sub-agents.",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "Toyota question"},
		}),
		ChatModel: &delegateMockModel{toolCallName: toolName},
		SubAgents: map[string]*SubAgent{
			toolName: {
				Indicator: "toyota",
				Run: func(_ context.Context, msgs []*schema.Message) (*schema.Message, error) {
					called = true
					if len(msgs) != 1 || msgs[0].Content == "" {
						t.Fatalf("expected single user query message, got %+v", msgs)
					}
					return &schema.Message{Role: schema.Assistant, Content: "from sub-agent"}, nil
				},
			},
		},
	})

	out, err := graph.Invoke(context.Background(), SupervisorInput{
		SessionID: uuid.New(),
		UserQuery: "",
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if !called {
		t.Fatal("expected sub-agent Run to be called")
	}
	if out.CalledAgent != toolName {
		t.Fatalf("expected called_agent %q, got %q", toolName, out.CalledAgent)
	}
	if out.Message.Content != "from sub-agent" {
		t.Fatalf("unexpected response: %q", out.Message.Content)
	}
}
