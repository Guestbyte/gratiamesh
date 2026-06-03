package handlers

import (
	"testing"

	"gratia/internal/llmutil"
)

func TestMergeLLMForProbe_validation(t *testing.T) {
	_, _, err := mergeLLMForProbe(t.Context(), nil, LLMTestConnectionRequest{})
	if err == nil {
		t.Fatal("expected error for empty request")
	}
	if err.Error() != errProbeNeedsProviderModel().Error() {
		t.Fatalf("got %q", err.Error())
	}
}

func TestLLMTestConnectionRequest_embeddingType(t *testing.T) {
	extra, err := buildLLMExtraJSON(LLMRequest{
		Type: llmutil.TypeEmbedding,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !llmutil.IsEmbedding(extra) {
		t.Fatal("expected embedding type in extra")
	}
}
