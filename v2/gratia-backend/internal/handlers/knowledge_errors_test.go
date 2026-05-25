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
