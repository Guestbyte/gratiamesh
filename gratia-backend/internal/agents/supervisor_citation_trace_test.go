package agents

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gratia/internal/agents/memory"
	"gratia/internal/guardrails"
	"gratia/internal/llmgateway"
	"gratia/internal/runstep"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

func TestRequireRAGCitationOnlyAfterSearch(t *testing.T) {
	doc := &schema.Document{ID: "chunk-1", Content: "verified", MetaData: map[string]any{"knowledge_id": "k1", "vector_score": 0.9}}
	tests := []struct {
		name      string
		query     string
		retriever retriever.Retriever
		tool      bool
		toolDocs  bool
		stream    bool
		blocked   bool
	}{
		{name: "hola without search", query: "Hola"},
		{name: "hola without search streaming", query: "Hola", stream: true},
		{name: "hola with default automatic retrieval", query: "Hola!", retriever: &mockRetriever{}},
		{name: "greeting followed by question", query: "Hola, what is the premium?", retriever: &mockRetriever{}, blocked: true},
		{name: "automatic retrieval empty", query: "What is the premium?", retriever: &mockRetriever{}, blocked: true},
		{name: "automatic retrieval empty streaming", query: "What is the premium?", retriever: &mockRetriever{}, stream: true, blocked: true},
		{name: "automatic retrieval hit", query: "What is the premium?", retriever: &mockRetriever{docs: []*schema.Document{doc}}},
		{name: "tool search empty", query: "What is the premium?", tool: true, blocked: true},
		{name: "greeting with explicit empty search", query: "Hola", tool: true, blocked: true},
		{name: "tool search hit", query: "What is the premium?", tool: true, toolDocs: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var steps []runstep.Step
			ctx, _ := WithRunTrace(context.Background())
			ctx = runstep.Bind(ctx, "en", func(s runstep.Step) { steps = append(steps, s) })
			cfg := SupervisorConfig{
				AgentID:            uuid.New(),
				MessageStore:       memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: tt.query}}),
				ChatModel:          &mockChatModel{},
				Retriever:          tt.retriever,
				RequireRAGCitation: true,
			}
			if tt.stream {
				cfg.ChatModel = &streamChatModel{chunks: []string{"answer with context"}}
				cfg.StreamEmit = func(*schema.Message) {}
			}
			if tt.tool {
				cfg.ChatModel = &leafToolMockModel{}
				cfg.Tools = []Tool{{
					Name: "search_knowledge",
					Run: func(ctx context.Context, _ json.RawMessage) (string, error) {
						if tt.toolDocs {
							RecordKnowledgeDocs(ctx, []*schema.Document{doc}, KnowledgeViaTool, MinVectorScoreTool)
							return "[{\"content\":\"verified\"}]", nil
						}
						return "[]", nil
					},
				}}
			}
			out, err := NewSupervisorGraph(cfg).Invoke(ctx, SupervisorInput{SessionID: uuid.New()})
			if err != nil {
				t.Fatal(err)
			}
			var guard []runstep.Step
			for _, s := range runstep.Compact(steps) {
				if s.Kind == "guardrail_stop" {
					guard = append(guard, s)
				}
			}
			if tt.blocked {
				if out.GuardrailKind != guardrails.KindRequireRAGCitation {
					t.Fatalf("want citation block, got %q", out.GuardrailKind)
				}
				want := "guardrail: require_rag_citation — Knowledge search returned 0 verified sources"
				if len(guard) != 1 || guard[0].Label != want {
					t.Fatalf("want trace %q, got %+v", want, guard)
				}
				return
			}
			if out.GuardrailKind != "" || len(guard) != 0 {
				t.Fatalf("unexpected guardrail %q, steps %+v", out.GuardrailKind, guard)
			}
			want := "answer with context"
			if tt.tool {
				want = "Use make dev from the playbook."
			}
			if out.Message == nil || out.Message.Content != want {
				t.Fatalf("original reply changed: %+v", out.Message)
			}
		})
	}
}

func TestGuardrailStopsEmitTrace(t *testing.T) {
	tests := []struct {
		name   string
		kind   string
		config func(*SupervisorConfig)
	}{
		{"spend", guardrails.KindSpendCap, func(c *SupervisorConfig) {
			c.ChatModel = &alwaysToolMockModel{}
			c.RunBudget = &guardrails.RunBudget{MaxTokensPerRun: 1}
		}},
		{"retries", guardrails.KindMaxRetries, func(c *SupervisorConfig) {
			c.ChatModel = &alwaysToolMockModel{}
			c.RunBudget = &guardrails.RunBudget{MaxLLMCalls: 1}
		}},
		{"schema", guardrails.KindOutputSchema, func(c *SupervisorConfig) {
			c.OutputSchema = []byte("{\"type\":\"object\"}")
		}},
		{"content filter", guardrails.KindContentFilter, func(c *SupervisorConfig) {
			c.ChatModel = &filterChatModel{}
		}},
		{"doom loop", guardrails.KindDoomLoop, func(c *SupervisorConfig) {
			c.ChatModel = &alwaysToolMockModel{}
			c.RunBudget = &guardrails.RunBudget{MaxLLMCalls: 4, DoomLoopThreshold: 2, DoomLoopThresholdSet: true}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var steps []runstep.Step
			ctx, _ := WithRunTrace(context.Background())
			ctx, _ = llmgateway.WithUsageAccumulator(ctx)
			ctx = runstep.Bind(ctx, "es", func(s runstep.Step) { steps = append(steps, s) })
			cfg := SupervisorConfig{
				AgentID:      uuid.New(),
				MessageStore: memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "go"}}),
				ChatModel:    &mockChatModel{},
				Tools: []Tool{{Name: "search_knowledge", Run: func(context.Context, json.RawMessage) (string, error) {
					return "[]", nil
				}}},
			}
			tt.config(&cfg)
			if _, err := NewSupervisorGraph(cfg).Invoke(ctx, SupervisorInput{SessionID: uuid.New()}); err != nil {
				t.Fatal(err)
			}
			for _, s := range runstep.Compact(steps) {
				if s.Kind == "guardrail_stop" && strings.HasPrefix(s.Label, "guardrail: "+tt.kind+" — ") && s.Detail != "" {
					return
				}
			}
			t.Fatalf("missing %s trace: %+v", tt.kind, steps)
		})
	}
}

type filterChatModel struct{ mockChatModel }

func (m *filterChatModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return nil, errors.New("content_filter")
}
