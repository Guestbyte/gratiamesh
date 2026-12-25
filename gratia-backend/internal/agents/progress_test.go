package agents

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/agents/memory"
	"gratia/internal/runstep"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type scriptedProgressModel struct {
	turns []*schema.Message
	idx   int
}

func (m *scriptedProgressModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	if m.idx >= len(m.turns) {
		return &schema.Message{Role: schema.Assistant, Content: "done"}, nil
	}
	out := m.turns[m.idx]
	m.idx++
	return out, nil
}

func (m *scriptedProgressModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, _ := m.Generate(context.Background(), nil)
	sr, sw := schema.Pipe[*schema.Message](4)
	go func() {
		defer sw.Close()
		if msg.Content != "" {
			sw.Send(&schema.Message{Role: schema.Assistant, Content: msg.Content}, nil)
		}
		if len(msg.ToolCalls) > 0 {
			sw.Send(&schema.Message{Role: schema.Assistant, ToolCalls: msg.ToolCalls}, nil)
		}
		sw.Send(nil, io.EOF)
	}()
	return sr, nil
}

func (m *scriptedProgressModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func TestConversationalProgressDivertsPreamblesAndKeepsMessageContentClean(t *testing.T) {
	sessionID := uuid.New()
	store := memory.NewSliceMessageStore([]*schema.Message{
		{Role: schema.User, Content: "¿Cuántos agentes hay?"},
	})
	mdl := &scriptedProgressModel{
		turns: []*schema.Message{
			{
				Role:    schema.Assistant,
				Content: "Voy a revisar los agentes configurados usando gm_list_agents.",
				ToolCalls: []schema.ToolCall{
					{ID: "c1", Function: schema.FunctionCall{Name: "gm_list_agents", Arguments: "{}"}},
				},
			},
			{
				Role:    schema.Assistant,
				Content: "", // silent second round -> should trigger deterministic fallback
				ToolCalls: []schema.ToolCall{
					{ID: "c2", Function: schema.FunctionCall{Name: "search_knowledge", Arguments: `{"query":"agentes"}`}},
				},
			},
			{
				Role:    schema.Assistant,
				Content: "Hay 5 agentes activos.",
			},
		},
	}

	var streamed strings.Builder
	var steps []runstep.Step
	ctx := runstep.Bind(context.Background(), "es", func(s runstep.Step) {
		steps = append(steps, s)
	})

	pol := &contextpolicy.Policy{
		ProgressNarration: &contextpolicy.ProgressNarration{
			Mode:       contextpolicy.ProgressModeConversational,
			Style:      contextpolicy.ProgressStyleChatBubbles,
			MinDelayMS: 1,
			MaxUpdates: 4,
		},
	}
	g := NewSupervisorGraph(SupervisorConfig{
		AgentID:       uuid.New(),
		AgentName:     "TestAssistant",
		ChatModel:     mdl,
		MessageStore:  store,
		ContextPolicy: pol,
		Tools: []Tool{
			{
				Name: "gm_list_agents",
				Run:  func(_ context.Context, _ json.RawMessage) (string, error) { time.Sleep(2 * time.Millisecond); return `{"count":5}`, nil },
			},
			{
				Name: "search_knowledge",
				Run:  func(_ context.Context, _ json.RawMessage) (string, error) { return `{"hits":["ok"]}`, nil },
			},
		},
		StreamEmit: func(m *schema.Message) {
			streamed.WriteString(m.Content)
		},
	})

	out, err := g.Invoke(ctx, SupervisorInput{SessionID: sessionID})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if out.Message == nil || out.Message.Content != "Hay 5 agentes activos." {
		t.Fatalf("Message.Content polluted: %#v", out.Message)
	}
	if streamed.String() != "Hay 5 agentes activos." {
		t.Fatalf("streamed answer leaked preamble: %q", streamed.String())
	}

	var progressSteps []runstep.Step
	for _, s := range steps {
		if s.Kind == runstep.KindProgress {
			progressSteps = append(progressSteps, s)
		}
	}
	if len(progressSteps) != 2 {
		t.Fatalf("expected 2 progress steps (1 preamble + 1 fallback), got %d: %+v", len(progressSteps), progressSteps)
	}
	if strings.Contains(progressSteps[0].Label, "gm_list_agents") {
		t.Fatalf("first progress leaked tool name: %q", progressSteps[0].Label)
	}
	if progressSteps[0].Style != contextpolicy.ProgressStyleChatBubbles {
		t.Fatalf("expected chat_bubbles style, got %q", progressSteps[0].Style)
	}
	if !strings.Contains(progressSteps[1].Label, "conocimiento") {
		t.Fatalf("expected Spanish knowledge fallback on silent round, got %q", progressSteps[1].Label)
	}
}

func TestProgressMaxUpdatesCap(t *testing.T) {
	sessionID := uuid.New()
	store := memory.NewSliceMessageStore([]*schema.Message{
		{Role: schema.User, Content: "Check"},
	})
	mdl := &scriptedProgressModel{
		turns: []*schema.Message{
			{
				Role:      schema.Assistant,
				Content:   "First check.",
				ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "t1", Arguments: "{}"}}},
			},
			{
				Role:      schema.Assistant,
				Content:   "Second check.",
				ToolCalls: []schema.ToolCall{{ID: "c2", Function: schema.FunctionCall{Name: "t2", Arguments: "{}"}}},
			},
			{Role: schema.Assistant, Content: "Final."},
		},
	}
	var progressCount int
	ctx := runstep.Bind(context.Background(), "en", func(s runstep.Step) {
		if s.Kind == runstep.KindProgress {
			progressCount++
		}
	})
	g := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		ChatModel:    mdl,
		MessageStore: store,
		ContextPolicy: &contextpolicy.Policy{
			ProgressNarration: &contextpolicy.ProgressNarration{
				Mode:       contextpolicy.ProgressModeConversational,
				Style:      contextpolicy.ProgressStyleTimeline,
				MinDelayMS: 1,
				MaxUpdates: 1,
			},
		},
		Tools: []Tool{
			{Name: "t1", Run: func(_ context.Context, _ json.RawMessage) (string, error) { time.Sleep(2 * time.Millisecond); return "ok1", nil }},
			{Name: "t2", Run: func(_ context.Context, _ json.RawMessage) (string, error) { return "ok2", nil }},
		},
	})
	out, err := g.Invoke(ctx, SupervisorInput{SessionID: sessionID})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if out.Message.Content != "Final." {
		t.Fatalf("unexpected final: %q", out.Message.Content)
	}
	if progressCount != 1 {
		t.Fatalf("expected max_updates=1 cap, got %d", progressCount)
	}
}
