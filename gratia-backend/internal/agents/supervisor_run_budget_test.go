package agents

import (
	"context"
	"encoding/json"
	"testing"

	"gratia/internal/agents/memory"
	"gratia/internal/guardrails"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type alwaysToolMockModel struct {
	calls int
}

func (m *alwaysToolMockModel) Generate(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.calls++
	llmgateway.RecordUsage(ctx, 10, 5)
	return &schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{
			ID:   "call_x",
			Type: "function",
			Function: schema.FunctionCall{
				Name:      "search_knowledge",
				Arguments: `{"query":"loop"}`,
			},
		}},
	}, nil
}

func (m *alwaysToolMockModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}
func (m *alwaysToolMockModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}
func (m *alwaysToolMockModel) BindTools(_ []*schema.ToolInfo) error { return nil }

func TestSupervisorLeafMaxLLMCallsStops(t *testing.T) {
	mock := &alwaysToolMockModel{}
	ctx, _ := llmgateway.WithUsageAccumulator(context.Background())
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "loop",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "go"},
		}),
		ChatModel: mock,
		RunBudget: &guardrails.RunBudget{MaxLLMCalls: 2},
		Tools: []Tool{{
			Name: "search_knowledge",
			Run: func(_ context.Context, _ json.RawMessage) (string, error) {
				return `[{"content":"chunk"}]`, nil
			},
		}},
	})

	out, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New(), UserQuery: ""})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if out.GuardrailKind != guardrails.KindMaxRetries {
		t.Fatalf("want max_retries stop, got kind=%q msg=%v", out.GuardrailKind, out.Message)
	}
	if mock.calls != 2 {
		t.Fatalf("expected exactly 2 Generate calls, got %d", mock.calls)
	}
	if out.Message == nil || out.Message.Content == "" {
		t.Fatal("expected auditable stop message")
	}
}

func TestSupervisorLeafSpendCapStops(t *testing.T) {
	mock := &alwaysToolMockModel{}
	ctx, _ := llmgateway.WithUsageAccumulator(context.Background())
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "go"}}),
		ChatModel:    mock,
		RunBudget:    &guardrails.RunBudget{MaxTokensPerRun: 20},
		Tools: []Tool{{
			Name: "search_knowledge",
			Run:  func(_ context.Context, _ json.RawMessage) (string, error) { return "ok", nil },
		}},
	})

	out, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New()})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	// First Generate records 15 tokens; second would push over after another 15,
	// but CheckSpendCap after first call (used=15) still allows; after second Generate used=30 >= 20 → stop.
	// With max tokens 20: after first Generate used=15 allow + tool; before/after second Generate blocks.
	if out.GuardrailKind != guardrails.KindSpendCap && out.GuardrailKind != guardrails.KindMaxRetries {
		// With default tool rounds, spend_cap should fire.
		t.Fatalf("want spend_cap (or retries), got %q content=%v", out.GuardrailKind, out.Message)
	}
	if out.GuardrailKind != guardrails.KindSpendCap {
		t.Fatalf("want spend_cap, got %q", out.GuardrailKind)
	}
}

func TestRequireRAGCitationWithoutHits(t *testing.T) {
	mock := &leafToolMockModel{}
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:            uuid.New(),
		MessageStore:       memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "q"}}),
		ChatModel:          mock,
		RequireRAGCitation: true,
		Tools: []Tool{{
			Name: "search_knowledge",
			Run:  func(_ context.Context, _ json.RawMessage) (string, error) { return "[]", nil },
		}},
	})
	ctx, _ := WithRunTrace(context.Background())
	out, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New()})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if out.GuardrailKind != guardrails.KindRequireRAGCitation {
		t.Fatalf("want citation block, got %q msg=%v", out.GuardrailKind, out.Message)
	}
	if out.Message == nil || out.Message.Content == "" {
		t.Fatal("expected refusal message")
	}
}

func TestRequireCitationAllowsWebHits(t *testing.T) {
	out := &SupervisorOutput{
		Message: &schema.Message{Role: schema.Assistant, Content: "based on search"},
		Citations: []CitationHit{{
			SourceURI: "https://news.example/x",
			FileName:  "News",
			Via:       "web",
			Score:     0.8,
			ChunkID:   "https://news.example/x",
		}},
	}
	applyRequireRAGCitation(out, true, nil, true)
	if out.GuardrailKind != "" {
		t.Fatalf("web citations should satisfy require_citation, got kind=%q", out.GuardrailKind)
	}
}

func TestRequireCitationAllowsMemoryToolExec(t *testing.T) {
	out := &SupervisorOutput{
		Message: &schema.Message{Role: schema.Assistant, Content: "pref is Spanish"},
	}
	applyRequireRAGCitation(out, true, []ToolExecutionHit{{
		Name:   "memory_write_page__support-hub-prefs",
		Result: `{"ok":true}`,
	}}, true)
	if out.GuardrailKind != "" {
		t.Fatalf("memory tool should satisfy require_citation, got kind=%q", out.GuardrailKind)
	}
}

func TestRequireCitationAllowsMCPToolExec(t *testing.T) {
	out := &SupervisorOutput{
		Message: &schema.Message{Role: schema.Assistant, Content: "title from tool"},
	}
	// ToolType/MCP meta often missing on the hit (set only inside Tool.Run).
	applyRequireRAGCitation(out, true, []ToolExecutionHit{{
		Name:   "fetch_post",
		Result: `{"ok":true,"data":{"title":"sunt aut facere"}}`,
	}}, true)
	if out.GuardrailKind != "" {
		t.Fatalf("MCP tool should satisfy require_citation, got kind=%q", out.GuardrailKind)
	}
}

func TestRequireCitationIgnoresEmptySearchKnowledge(t *testing.T) {
	out := &SupervisorOutput{
		Message: &schema.Message{Role: schema.Assistant, Content: "guess"},
	}
	applyRequireRAGCitation(out, true, []ToolExecutionHit{{
		Name:   "search_knowledge",
		Result: "[]",
	}}, true)
	if out.GuardrailKind != guardrails.KindRequireRAGCitation {
		t.Fatalf("empty search_knowledge must not satisfy citation, got %q", out.GuardrailKind)
	}
}
