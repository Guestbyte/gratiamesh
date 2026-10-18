package handlers

import (
	"testing"
)

func TestDecodeAgentChatReasoning(t *testing.T) {
	maxTokens := 128
	got, err := decodeAgentChatReasoning([]byte(`{"reasoning":{"effort":"low","max_tokens":128}}`))
	if err != nil {
		t.Fatalf("decode reasoning: %v", err)
	}
	if got == nil || got.Effort != "low" || got.MaxTokens == nil || *got.MaxTokens != maxTokens {
		t.Fatalf("decoded reasoning = %#v, want effort low and max_tokens %d", got, maxTokens)
	}

	got, err = decodeAgentChatReasoning([]byte(`{"model":"agent"}`))
	if err != nil {
		t.Fatalf("decode absent reasoning: %v", err)
	}
	if got != nil {
		t.Fatalf("absent reasoning must remain nil for configured defaults, got %#v", got)
	}

	got, err = decodeAgentChatReasoning([]byte(`{"reasoning":{}}`))
	if err != nil {
		t.Fatalf("decode empty reasoning object: %v", err)
	}
	if got == nil {
		t.Fatal("explicit empty reasoning object must be retained to suppress defaults")
	}
}
