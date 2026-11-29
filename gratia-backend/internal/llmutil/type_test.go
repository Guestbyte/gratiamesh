package llmutil

import "testing"

func TestTypeFromExtra(t *testing.T) {
	tests := []struct {
		name  string
		extra []byte
		want  string
	}{
		{"empty", nil, "llm"},
		{"embeddings", []byte(`{"gm":{"type":"embeddings"}}`), TypeEmbedding},
		{"embed alias", []byte(`{"gm":{"type":"embed"}}`), TypeEmbedding},
		{"decisions", []byte(`{"gm":{"type":"decisions"}}`), TypeDecisions},
		{"decision alias", []byte(`{"gm":{"type":"decision"}}`), TypeDecisions},
		{"chat default", []byte(`{"gm":{"type":"llm"}}`), "llm"},
		{"legacy sofia envelope", []byte(`{"sofia":{"type":"embeddings"}}`), TypeEmbedding},
		{"legacy sofia chat", []byte(`{"sofia":{"type":"llm"}}`), "llm"},
		{"gm wins over legacy", []byte(`{"gm":{"type":"llm"},"sofia":{"type":"embeddings"}}`), "llm"},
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
	if NormalizeType("EMBED") != TypeEmbedding {
		t.Fatalf("expected embeddings")
	}
	if NormalizeType("system1") != TypeDecisions {
		t.Fatalf("expected decisions")
	}
	if NormalizeType("") != "llm" {
		t.Fatalf("expected llm default")
	}
}

func TestIsEmbedding(t *testing.T) {
	if !IsEmbedding([]byte(`{"gm":{"type":"embeddings"}}`)) {
		t.Fatal("expected embedding")
	}
	if !IsEmbedding([]byte(`{"sofia":{"type":"embeddings"}}`)) {
		t.Fatal("expected legacy sofia envelope to be honored")
	}
	if IsEmbedding(nil) {
		t.Fatal("nil extra is chat llm")
	}
}

func TestIsDecisions(t *testing.T) {
	if !IsDecisions([]byte(`{"gm":{"type":"decisions"}}`)) {
		t.Fatal("expected decisions")
	}
	if IsDecisions([]byte(`{"gm":{"type":"embeddings"}}`)) {
		t.Fatal("embeddings is not decisions")
	}
	if IsDecisions(nil) {
		t.Fatal("nil extra is chat llm")
	}
}
