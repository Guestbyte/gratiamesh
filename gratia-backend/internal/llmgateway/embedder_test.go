package llmgateway

import (
	"errors"
	"io"
	"testing"

	"github.com/pgvector/pgvector-go"
)

func TestIsTransientEmbedError(t *testing.T) {
	if !isTransientEmbedError(io.ErrUnexpectedEOF) {
		t.Fatal("unexpected EOF should be transient")
	}
	if !isTransientEmbedError(errors.New("embeddings: status 503: unavailable")) {
		t.Fatal("503 should be transient")
	}
	if isTransientEmbedError(errors.New("embeddings: status 400: bad request")) {
		t.Fatal("400 should not be transient")
	}
}

func TestNormalizeBifrostEmbeddingModel(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"openai/text-embedding-3-small/1536", "openai/text-embedding-3-small"},
		{"openai/text-embedding-3-small", "openai/text-embedding-3-small"},
		{"text-embedding-3-small", "openai/text-embedding-3-small"},
		{"", "openai/text-embedding-3-small"},
	}
	for _, tc := range tests {
		if got := NormalizeBifrostEmbeddingModel(tc.in); got != tc.want {
			t.Fatalf("NormalizeBifrostEmbeddingModel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidateEmbeddingBatch_rejectsEmptyVectors(t *testing.T) {
	err := validateEmbeddingBatch([]pgvector.Vector{
		pgvector.NewVector([]float32{1, 2}),
		{},
	}, "openai/text-embedding-3-small")
	if err == nil {
		t.Fatal("expected error for empty vector slot")
	}
}

func TestValidateEmbeddingBatch_ok(t *testing.T) {
	if err := validateEmbeddingBatch([]pgvector.Vector{
		pgvector.NewVector([]float32{1}),
	}, "m"); err != nil {
		t.Fatal(err)
	}
}

func TestNewBifrostEmbedder_keepsProviderPrefix(t *testing.T) {
	c := NewBifrostClient("http://localhost:8080")
	e := NewBifrostEmbedder(c.(*BifrostClient), "openai/text-embedding-3-small/1536")
	if e.model != "openai/text-embedding-3-small" {
		t.Fatalf("model = %q, want openai/text-embedding-3-small", e.model)
	}
}
