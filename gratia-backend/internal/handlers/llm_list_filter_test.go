package handlers

import (
	"testing"

	"gratia/internal/db"
)

func TestFilterLLMsByType(t *testing.T) {
	llms := []db.GratiaLLM{
		{Name: "chat", Extra: []byte(`{"sofia":{"type":"llm"}}`)},
		{Name: "embed", Extra: []byte(`{"sofia":{"type":"embeddings"}}`)},
	}
	typeFilter := llmTypeEmbedding
	filtered := make([]db.GratiaLLM, 0)
	for _, llm := range llms {
		if llmTypeFromExtraJSON(llm.Extra) == typeFilter {
			filtered = append(filtered, llm)
		}
	}
	if len(filtered) != 1 || filtered[0].Name != "embed" {
		t.Fatalf("got %+v", filtered)
	}
}
