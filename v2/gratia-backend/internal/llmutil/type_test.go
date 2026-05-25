package llmutil

import "testing"

func TestTypeFromExtra(t *testing.T) {
	tests := []struct {
		name  string
		extra []byte
		want  string
	}{
		{"empty", nil, "llm"},
		{"embeddings", []byte(`{"sofia":{"type":"embeddings"}}`), TypeEmbedding},
		{"embed alias", []byte(`{"sofia":{"type":"embed"}}`), TypeEmbedding},
		{"chat default", []byte(`{"sofia":{"type":"llm"}}`), "llm"},
		{"invalid json", []byte(`{`), "llm"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := TypeFromExtra(tc.extra); got != tc.want {
				t.Fatalf("TypeFromExtra() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNormalizeType(t *testing.T) {
	if NormalizeType("EMBEDDING") != TypeEmbedding {
		t.Fatalf("expected embeddings")
	}
	if NormalizeType("") != "llm" {
		t.Fatalf("expected llm default")
	}
}

func TestIsEmbedding(t *testing.T) {
	if !IsEmbedding([]byte(`{"sofia":{"type":"embeddings"}}`)) {
		t.Fatal("expected embedding")
	}
	if IsEmbedding(nil) {
		t.Fatal("nil extra is chat llm")
	}
}
