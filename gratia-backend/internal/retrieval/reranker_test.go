package retrieval

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestNoopReranker_AllWhenTopNGreater(t *testing.T) {
	docs := []*schema.Document{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	out, err := NoopReranker{}.Rerank(context.Background(), "q", docs, 10)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("expected 3 docs (topN > len), got %d", len(out))
	}
}

func TestNoopReranker_TruncatesWhenTopNLess(t *testing.T) {
	docs := []*schema.Document{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	out, err := NoopReranker{}.Rerank(context.Background(), "q", docs, 2)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 docs (truncate), got %d", len(out))
	}
	if out[0].ID != "a" || out[1].ID != "b" {
		t.Fatalf("expected first two docs, got %v / %v", out[0].ID, out[1].ID)
	}
}

func TestNoopReranker_ZeroOrNegativeTopNReturnsAll(t *testing.T) {
	docs := []*schema.Document{{ID: "a"}, {ID: "b"}}
	out, err := NoopReranker{}.Rerank(context.Background(), "q", docs, 0)
	if err != nil || len(out) != 2 {
		t.Fatalf("topN=0 must return all: err=%v len=%d", err, len(out))
	}
	out, err = NoopReranker{}.Rerank(context.Background(), "q", docs, -1)
	if err != nil || len(out) != 2 {
		t.Fatalf("topN<0 must return all: err=%v len=%d", err, len(out))
	}
}

func TestSortByScoreDesc_OrdersHighestFirst(t *testing.T) {
	docs := []*schema.Document{
		{ID: "low", MetaData: map[string]any{"score": 0.1}},
		{ID: "high", MetaData: map[string]any{"score": 0.9}},
		{ID: "mid", MetaData: map[string]any{"score": 0.5}},
	}
	SortByScoreDesc(docs)
	if docs[0].ID != "high" || docs[1].ID != "mid" || docs[2].ID != "low" {
		t.Fatalf("wrong order: %v", []string{docs[0].ID, docs[1].ID, docs[2].ID})
	}
}

func TestSortByScoreDesc_HandlesMissingMetadata(t *testing.T) {
	docs := []*schema.Document{
		{ID: "noMeta"},
		{ID: "scored", MetaData: map[string]any{"score": 0.1}},
	}
	SortByScoreDesc(docs)
	if docs[0].ID != "scored" {
		t.Fatalf("expected scored first, got %q", docs[0].ID)
	}
}
