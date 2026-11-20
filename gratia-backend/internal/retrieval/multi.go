package retrieval

import (
	"context"
	"fmt"
	"sync"

	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"golang.org/x/sync/errgroup"
)

// MultiRetriever runs child retrievers in parallel, min-max normalizes scores
// per source, then merges to topK.
type MultiRetriever struct {
	children []retriever.Retriever
	topK     int
}

// NewMultiRetriever wires parallel merge across sources.
func NewMultiRetriever(children []retriever.Retriever, topK int) (*MultiRetriever, error) {
	if len(children) == 0 {
		return nil, fmt.Errorf("at least one retriever required")
	}
	if topK <= 0 {
		topK = 10
	}
	return &MultiRetriever{children: children, topK: topK}, nil
}

// CandidatePoolSize returns the widest pool among hybrid children (for metrics/tests).
func (m *MultiRetriever) CandidatePoolSize() int {
	if m == nil {
		return 0
	}
	max := 0
	for _, ch := range m.children {
		if h, ok := ch.(*EinoHybridRetriever); ok {
			if n := h.CandidatePoolSize(); n > max {
				max = n
			}
		}
	}
	if max == 0 {
		max = m.topK * 2
	}
	return max
}

func (m *MultiRetriever) Retrieve(ctx context.Context, query string, opts ...retriever.Option) ([]*schema.Document, error) {
	if m == nil {
		return nil, fmt.Errorf("retriever not configured")
	}
	options := retriever.GetCommonOptions(&retriever.Options{TopK: &m.topK}, opts...)
	topK := m.topK
	if options.TopK != nil {
		topK = *options.TopK
	}

	type batch struct {
		docs []*schema.Document
	}
	batches := make([]batch, len(m.children))
	g, gctx := errgroup.WithContext(ctx)
	var mu sync.Mutex
	for i, child := range m.children {
		i, child := i, child
		g.Go(func() error {
			docs, err := child.Retrieve(gctx, query, opts...)
			if err != nil {
				return fmt.Errorf("retriever[%d]: %w", i, err)
			}
			mu.Lock()
			batches[i].docs = docs
			mu.Unlock()
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}

	merged := make([]*schema.Document, 0, topK*len(m.children))
	for _, b := range batches {
		normalizeScoresMinMax(b.docs)
		merged = append(merged, b.docs...)
	}
	SortByScoreDesc(merged)
	if topK > 0 && len(merged) > topK {
		merged = merged[:topK]
	}
	return merged, nil
}

// normalizeScoresMinMax scales score/vector_score in-place to [0,1] per batch.
func normalizeScoresMinMax(docs []*schema.Document) {
	if len(docs) == 0 {
		return
	}
	minS, maxS := mathExtremeDocs(docs)
	if maxS <= minS {
		return
	}
	span := maxS - minS
	for _, d := range docs {
		if d == nil || d.MetaData == nil {
			continue
		}
		raw, ok := scoreFromMeta(d.MetaData)
		if !ok {
			continue
		}
		norm := (raw - minS) / span
		d.MetaData["score"] = norm
		d.MetaData["vector_score"] = norm
	}
}

func mathExtremeDocs(docs []*schema.Document) (min, max float64) {
	first := true
	for _, d := range docs {
		if d == nil || d.MetaData == nil {
			continue
		}
		s, ok := scoreFromMeta(d.MetaData)
		if !ok {
			continue
		}
		if first {
			min, max = s, s
			first = false
			continue
		}
		if s < min {
			min = s
		}
		if s > max {
			max = s
		}
	}
	return min, max
}

func scoreFromMeta(meta map[string]any) (float64, bool) {
	if v, ok := meta["vector_score"]; ok {
		if f, ok := toFloat64(v); ok {
			return f, true
		}
	}
	if v, ok := meta["score"]; ok {
		if f, ok := toFloat64(v); ok {
			return f, true
		}
	}
	return 0, false
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}
