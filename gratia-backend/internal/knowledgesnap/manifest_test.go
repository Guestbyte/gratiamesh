package knowledgesnap

import (
	"errors"
	"testing"
)

func TestGate(t *testing.T) {
	m := Manifest{EmbeddingModel: "openrouter/openai/text-embedding-3-small", EmbeddingDim: 3}
	if err := Gate(m, m.EmbeddingModel, 0); err != nil {
		t.Fatal(err)
	}
	if err := Gate(m, "other/model", 0); !errors.Is(err, ErrModelMismatch) {
		t.Fatalf("model: %v", err)
	}
	if err := Gate(m, m.EmbeddingModel, 4); !errors.Is(err, ErrModelMismatch) {
		t.Fatalf("dim: %v", err)
	}
}

func TestParquetRoundTrip(t *testing.T) {
	in := []EmbeddingRow{{
		ChunkID:   "11111111-1111-1111-1111-111111111111",
		Ord:       2,
		Content:   "alpha marker",
		Embedding: []float32{0.25, -0.5, 0.75},
	}}
	body, err := writeParquet(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := readParquet(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Content != in[0].Content || len(out[0].Embedding) != 3 {
		t.Fatalf("got %#v", out)
	}
	for i, v := range in[0].Embedding {
		if out[0].Embedding[i] != v {
			t.Fatalf("embedding[%d] = %v", i, out[0].Embedding[i])
		}
	}
}
