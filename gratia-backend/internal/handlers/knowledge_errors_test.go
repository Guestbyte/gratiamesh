package handlers

import (
	"errors"
	"strings"
	"testing"

	"gratia/internal/knowledgesvc"
)

func TestFriendlyEmbeddingError_apiKey(t *testing.T) {
	err := errors.New(`embeddings: status 400: API key not valid`)
	msg := friendlyEmbeddingError(err)
	if !strings.Contains(msg, "API key") {
		t.Fatalf("got %q", msg)
	}
}

func TestWriteKnowledgeEmbeddingError_matchesUnavailable(t *testing.T) {
	err := errors.Join(knowledgesvc.ErrEmbeddingUnavailable, errors.New("API key not valid"))
	if !strings.Contains(friendlyEmbeddingError(err), "API key") {
		t.Fatal("expected api key hint")
	}
}

func TestFriendlyEmbeddingError_pgvectorDimensions(t *testing.T) {
	cases := []struct {
		raw         string
		wantDim     string
		wantPattern []string
	}{
		{
			raw:         `upsert embeddings: ERROR: vector cannot have more than 16000 dimensions (SQLSTATE 54000)`,
			wantDim:     "",
			wantPattern: []string{"16000", "embedding model"},
		},
		{
			raw:         `embed batch: embedding model "openrouter/openai/text-embedding-3-small" returned 18432 dimensions (pgvector max is 16000)`,
			wantDim:     "18432",
			wantPattern: []string{"18432", "text-embedding-3-small", "gemini-embedding-001"},
		},
	}
	for _, tc := range cases {
		msg := friendlyEmbeddingError(errors.New(tc.raw))
		for _, p := range tc.wantPattern {
			if !strings.Contains(msg, p) {
				t.Fatalf("input %q: friendly msg should contain %q; got %q", tc.raw, p, msg)
			}
		}
		if tc.wantDim != "" && !strings.Contains(msg, tc.wantDim) {
			t.Fatalf("input %q: expected dim %q in msg %q", tc.raw, tc.wantDim, msg)
		}
	}
}

func TestFriendlyEmbeddingError_resourceNotFound(t *testing.T) {
	err := errors.New(`embeddings: status 404: {"error":{"message":"resource not found (404)"}}`)
	msg := friendlyEmbeddingError(err)
	if !strings.Contains(msg, "404") || !strings.Contains(strings.ToLower(msg), "provider/model_name") {
		t.Fatalf("got %q", msg)
	}
}
