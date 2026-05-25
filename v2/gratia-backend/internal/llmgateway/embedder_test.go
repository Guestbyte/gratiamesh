package llmgateway

import "testing"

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

func TestNewBifrostEmbedder_keepsProviderPrefix(t *testing.T) {
	c := NewBifrostClient("http://localhost:8080")
	e := NewBifrostEmbedder(c.(*BifrostClient), "openai/text-embedding-3-small/1536")
	if e.model != "openai/text-embedding-3-small" {
		t.Fatalf("model = %q, want openai/text-embedding-3-small", e.model)
	}
}
