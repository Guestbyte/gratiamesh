package retrieval

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
)

type stubRetriever struct {
	docs []*schema.Document
}

func (s stubRetriever) Retrieve(_ context.Context, _ string, _ ...retriever.Option) ([]*schema.Document, error) {
	return s.docs, nil
}

func TestMultiRetriever_minMaxMerge(t *testing.T) {
	a := stubRetriever{docs: []*schema.Document{
		{ID: "a1", MetaData: map[string]any{"score": 10.0, "vector_score": 10.0}},
		{ID: "a2", MetaData: map[string]any{"score": 20.0, "vector_score": 20.0}},
	}}
	b := stubRetriever{docs: []*schema.Document{
		{ID: "b1", MetaData: map[string]any{"score": 100.0, "vector_score": 100.0}},
		{ID: "b2", MetaData: map[string]any{"score": 200.0, "vector_score": 200.0}},
	}}
	mr, err := NewMultiRetriever([]retriever.Retriever{a, b}, 3)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := mr.Retrieve(context.Background(), "q")
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 3 {
		t.Fatalf("len=%d docs=%v", len(docs), docs)
	}
	// Highest normalized scores should float to top (both sources max = 1.0).
	if docs[0].ID != "a2" && docs[0].ID != "b2" {
		t.Fatalf("top doc=%s", docs[0].ID)
	}
}
