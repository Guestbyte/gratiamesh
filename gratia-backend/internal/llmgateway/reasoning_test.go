package llmgateway

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestNormalizeReasoningEffort(t *testing.T) {
	v, ok := NormalizeReasoningEffort(" High ")
	if !ok || v != ReasoningEffortHigh {
		t.Fatalf("got %q ok=%v", v, ok)
	}
	v, ok = NormalizeReasoningEffort("")
	if !ok || v != "" {
		t.Fatalf("empty: got %q ok=%v", v, ok)
	}
	_, ok = NormalizeReasoningEffort("turbo")
	if ok {
		t.Fatal("expected invalid")
	}
}

func TestEffectiveReasoningEffort(t *testing.T) {
	agent := pgtype.Text{String: "none", Valid: true}
	llm := pgtype.Text{String: "high", Valid: true}
	got := EffectiveReasoningEffort(agent, llm)
	if got == nil || *got != "none" {
		t.Fatalf("agent override: got %v", got)
	}
	got = EffectiveReasoningEffort(pgtype.Text{}, llm)
	if got == nil || *got != "high" {
		t.Fatalf("llm fallback: got %v", got)
	}
	got = EffectiveReasoningEffort(pgtype.Text{}, pgtype.Text{})
	if got != nil {
		t.Fatalf("omit: got %v", got)
	}
}

func TestResolveChatReasoningRequestOverridesAgentAndLLM(t *testing.T) {
	agent := pgtype.Text{String: "none", Valid: true}
	llm := pgtype.Text{String: "high", Valid: true}
	maxTokens := 128
	requested := &ChatReasoning{Effort: "low", MaxTokens: &maxTokens}

	got := ResolveChatReasoning(agent, llm, requested)
	if got == nil || got.Effort != "low" || got.MaxTokens == nil || *got.MaxTokens != maxTokens {
		t.Fatalf("request reasoning = %#v, want caller config to override agent and LLM", got)
	}
}

func TestResolveChatReasoningWithoutRequestKeepsAgentOverLLM(t *testing.T) {
	agent := pgtype.Text{String: "none", Valid: true}
	llm := pgtype.Text{String: "high", Valid: true}

	got := ResolveChatReasoning(agent, llm, nil)
	if got == nil || got.Effort != "none" {
		t.Fatalf("default reasoning = %#v, want agent none to override LLM high", got)
	}
}

func TestResolveChatReasoningEmptyRequestObjectSuppressesDefaults(t *testing.T) {
	got := ResolveChatReasoning(pgtype.Text{String: "none", Valid: true}, pgtype.Text{String: "high", Valid: true}, &ChatReasoning{})
	if got == nil || got.Effort != "" || got.MaxTokens != nil {
		t.Fatalf("empty caller object = %#v, want empty reasoning object to win", got)
	}
}

func TestInjectReasoningIfAbsent(t *testing.T) {
	effort := "medium"
	p := map[string]any{"model": "x"}
	InjectReasoningIfAbsent(p, &effort)
	r, ok := p["reasoning"].(map[string]any)
	if !ok || r["effort"] != "medium" {
		t.Fatalf("inject: %#v", p["reasoning"])
	}
	p["reasoning"] = map[string]any{"effort": "low"}
	high := "high"
	InjectReasoningIfAbsent(p, &high)
	r = p["reasoning"].(map[string]any)
	if r["effort"] != "low" {
		t.Fatalf("must not override body: %#v", r)
	}
}
