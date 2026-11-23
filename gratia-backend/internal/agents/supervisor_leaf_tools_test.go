package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"gratia/internal/agents/memory"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type leafToolMockModel struct {
	calls      int
	lastFollow bool
}

func (m *leafToolMockModel) Generate(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.calls++
	if m.calls == 1 {
		return &schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:   "call_1",
				Type: "function",
				Function: schema.FunctionCall{
					Name:      "search_knowledge",
					Arguments: `{"query":"make dev"}`,
				},
			}},
		}, nil
	}
	m.lastFollow = len(msgs) > 0 && msgs[len(msgs)-1].Role == schema.Tool
	return &schema.Message{Role: schema.Assistant, Content: "Use make dev from the playbook."}, nil
}

func (m *leafToolMockModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func (m *leafToolMockModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m *leafToolMockModel) BindTools(_ []*schema.ToolInfo) error { return nil }

func TestSupervisorLeafExecutesTools(t *testing.T) {
	toolCalled := false
	mock := &leafToolMockModel{}
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "You are helpful.",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "How do I start dev?"},
		}),
		ChatModel: mock,
		Tools: []Tool{{
			Name:        "search_knowledge",
			Description: "search",
			Run: func(_ context.Context, args json.RawMessage) (string, error) {
				toolCalled = true
				var p struct {
					Query string `json:"query"`
				}
				if err := json.Unmarshal(args, &p); err != nil {
					return "", err
				}
				if p.Query != "make dev" {
					t.Fatalf("unexpected query %q", p.Query)
				}
				return `[{"content":"run make dev from deploy/k3s-dev"}]`, nil
			},
		}},
	})

	out, err := graph.Invoke(context.Background(), SupervisorInput{
		SessionID: uuid.New(),
		UserQuery: "",
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if !toolCalled {
		t.Fatal("expected search_knowledge to run server-side")
	}
	if out.Message == nil || out.Message.Content == "" {
		t.Fatalf("expected final assistant content, got %+v", out.Message)
	}
	if len(out.ToolCalls) > 0 {
		t.Fatalf("expected tool_calls cleared after execution, got %+v", out.ToolCalls)
	}
	if mock.calls != 2 {
		t.Fatalf("expected 2 model calls (tool request + final), got %d", mock.calls)
	}
	if !mock.lastFollow {
		t.Fatal("expected follow-up generate after tool result message")
	}
}

type emptyFollowMockModel struct {
	calls int
}

func (m *emptyFollowMockModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.calls++
	if m.calls == 1 {
		return &schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:   "call_1",
				Type: "function",
				Function: schema.FunctionCall{
					Name:      "fetch_post",
					Arguments: `{"post_id":2}`,
				},
			}, {
				ID:   "call_2",
				Type: "function",
				Function: schema.FunctionCall{
					Name:      "fetch_post",
					Arguments: `{"post_id":4}`,
				},
			}},
		}, nil
	}
	// Second call (after tools) and optional nudge: empty content.
	return &schema.Message{Role: schema.Assistant, Content: ""}, nil
}

func (m *emptyFollowMockModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func (m *emptyFollowMockModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m *emptyFollowMockModel) BindTools(_ []*schema.ToolInfo) error { return nil }

func TestSupervisorLeafRecoversEmptyFirstTurn(t *testing.T) {
	mock := &emptyFirstTurnMockModel{}
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "You are helpful.",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "sumar 1 + 1"},
		}),
		ChatModel: mock,
		Tools: []Tool{{
			Name:        "add",
			Description: "add",
			Run: func(_ context.Context, args json.RawMessage) (string, error) {
				return `{"ok":true,"data":{"sum":2}}`, nil
			},
		}},
	})

	out, err := graph.Invoke(context.Background(), SupervisorInput{
		SessionID: uuid.New(),
		UserQuery: "",
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if out.Message == nil || strings.TrimSpace(out.Message.Content) == "" {
		t.Fatalf("expected non-empty content after empty-first-turn recovery, got %+v", out.Message)
	}
	if mock.calls < 2 {
		t.Fatalf("expected nudge retry, got %d calls", mock.calls)
	}
}

type emptyFirstTurnMockModel struct {
	calls int
}

func (m *emptyFirstTurnMockModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func (m *emptyFirstTurnMockModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m *emptyFirstTurnMockModel) BindTools(_ []*schema.ToolInfo) error { return nil }

func (m *emptyFirstTurnMockModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.calls++
	switch m.calls {
	case 1:
		return &schema.Message{Role: schema.Assistant, Content: ""}, nil
	case 2:
		return &schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:       "call_add",
				Type:     "function",
				Function: schema.FunctionCall{Name: "add", Arguments: `{"a":1,"b":1}`},
			}},
		}, nil
	default:
		return &schema.Message{Role: schema.Assistant, Content: "2"}, nil
	}
}

func TestSupervisorLeafRecoversEmptyAfterParallelTools(t *testing.T) {
	mock := &emptyFollowMockModel{}
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "You are helpful.",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "dame posts 2 y 4"},
		}),
		ChatModel: mock,
		Tools: []Tool{{
			Name:        "fetch_post",
			Description: "fetch",
			Run: func(_ context.Context, args json.RawMessage) (string, error) {
				var p struct {
					PostID int `json:"post_id"`
				}
				_ = json.Unmarshal(args, &p)
				return fmt.Sprintf(`{"ok":true,"data":{"id":%d,"title":"t%d"}}`, p.PostID, p.PostID), nil
			},
		}},
	})

	out, err := graph.Invoke(context.Background(), SupervisorInput{
		SessionID: uuid.New(),
		UserQuery: "",
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if out.Message == nil || strings.TrimSpace(out.Message.Content) == "" {
		t.Fatalf("expected recovered non-empty content, got %+v", out.Message)
	}
	if !strings.Contains(out.Message.Content, "fetch_post") && !strings.Contains(out.Message.Content, "Tool results") {
		t.Fatalf("expected tool summary fallback, got %q", out.Message.Content)
	}
	if mock.calls < 2 {
		t.Fatalf("expected at least tool request + follow-up, got %d", mock.calls)
	}
}
