package retrieval

import (
	"context"
	"sort"

	"github.com/cloudwego/eino/schema"
)

// Reranker scores a candidate document set against the query and returns
// the top-N documents. Implementations may be local (cross-encoder) or
// remote (Cohere, Jina, Voyage, …). When a Reranker is not configured,
// callers MUST degrade gracefully by returning the input list sorted by
// their original score (or unchanged).
//
// Interface lives in `internal/retrieval` so both EinoHybridRetriever
// and any future retriever can share the contract. Concrete impls live
// in `internal/llmgateway/reranker_cohere.go`, `reranker_jina.go`, etc.
type Reranker interface {
	// Rerank returns the topN most relevant docs for query. If topN <= 0
	// the implementation returns all docs sorted by relevance. If
	// topN > len(docs) the implementation caps at len(docs).
	Rerank(ctx context.Context, query string, docs []*schema.Document, topN int) ([]*schema.Document, error)
}

// NoopReranker is the safe default: pass-through, no extra cost.
type NoopReranker struct{}

func (NoopReranker) Rerank(_ context.Context, _ string, docs []*schema.Document, topN int) ([]*schema.Document, error) {
	if topN <= 0 || topN >= len(docs) {
		return docs, nil
	}
	return docs[:topN], nil
}

// scoreFromDoc returns the "score" metadata if present (set by hybrid
// retriever), else 0. Documents without a score are kept last on ties.
func scoreFromDoc(d *schema.Document) float64 {
	if d == nil || d.MetaData == nil {
		return 0
	}
	if s, ok := d.MetaData["score"]; ok {
		switch v := s.(type) {
		case float64:
			return v
		case float32:
			return float64(v)
		case int:
			return float64(v)
		}
	}
	return 0
}

// SortByScoreDesc sorts documents by their score metadata in place.
// Used by NoopReranker and as a fallback when a real reranker fails.
func SortByScoreDesc(docs []*schema.Document) {
	sort.SliceStable(docs, func(i, j int) bool {
		return scoreFromDoc(docs[i]) > scoreFromDoc(docs[j])
	})
}
