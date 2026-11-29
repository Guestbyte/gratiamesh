package handlers

import (
	"testing"

	"gratia/internal/db"
)

func TestFilterLLMsByType(t *testing.T) {
	llms := []db.GratiaLLM{
		{Name: "chat", Extra: []byte(`{"gm":{"type":"llm"}}`)},
		{Name: "embed", Extra: []byte(`{"gm":{"type":"embeddings"}}`)},
		{Name: "jev", Extra: []byte(`{"gm":{"type":"decisions"}}`)},
	}
	filtered := filterLLMsByType(llms, "decision")
	if len(filtered) != 1 || filtered[0].Name != "jev" {
		t.Fatalf("decisions filter got %+v", filtered)
	}
	filtered = filterLLMsByType(llms, llmTypeEmbedding)
	if len(filtered) != 1 || filtered[0].Name != "embed" {
		t.Fatalf("embeddings filter got %+v", filtered)
	}
}
