package agents

import (
	"context"
	"sync"

	"github.com/cloudwego/eino/schema"
)

type runTraceKey struct{}

// KnowledgeVia identifies how a knowledge collection entered the run context.
const (
	KnowledgeViaPreinject = "preinject"
	KnowledgeViaTool      = "tool"
)

// Minimum vector cosine to attribute a knowledge hit. Pre-inject is stricter
// because rag_mode=always retrieves on every turn and weak RRF/trigram noise
// would otherwise mark all linked collections as "used".
const (
	MinVectorScorePreinject = 0.50
	MinVectorScoreTool      = 0.35
)

// KnowledgeHit is one collection that actually contributed retrieved chunks.
type KnowledgeHit struct {
	ID        string
	Chunks    int
	BestScore float64
	Via       string
}

// RunTrace accumulates knowledge collections that meaningfully contributed
// chunks during one agent invocation (pre-inject RAG and/or search_knowledge).
type RunTrace struct {
	mu   sync.Mutex
	hits map[string]*KnowledgeHit
	order []string
}

// WithRunTrace attaches a fresh accumulator to ctx.
func WithRunTrace(ctx context.Context) (context.Context, *RunTrace) {
	t := &RunTrace{hits: make(map[string]*KnowledgeHit)}
	return context.WithValue(ctx, runTraceKey{}, t), t
}

// RunTraceFromContext returns the accumulator, or nil.
func RunTraceFromContext(ctx context.Context) *RunTrace {
	t, _ := ctx.Value(runTraceKey{}).(*RunTrace)
	return t
}

// RecordKnowledgeDocs attributes collections from retrieved documents.
// Only docs with vector_score >= minScore count — weak hybrid matches are ignored.
func RecordKnowledgeDocs(ctx context.Context, docs []*schema.Document, via string, minScore float64) {
	t := RunTraceFromContext(ctx)
	if t == nil || len(docs) == 0 {
		return
	}
	for _, d := range docs {
		id, ok := knowledgeIDFromDocMeta(d)
		if !ok {
			continue
		}
		score := vectorScoreFromDocMeta(d)
		if score < minScore {
			continue
		}
		t.record(id, score, via)
	}
}

func (t *RunTrace) record(id string, score float64, via string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	h, ok := t.hits[id]
	if !ok {
		h = &KnowledgeHit{ID: id, Via: via, BestScore: score}
		t.hits[id] = h
		t.order = append(t.order, id)
	}
	h.Chunks++
	if score > h.BestScore {
		h.BestScore = score
	}
	// Prefer explicit tool attribution if both paths hit the same collection.
	if via == KnowledgeViaTool {
		h.Via = KnowledgeViaTool
	}
}

// KnowledgeHitsCopy returns attributed hits in first-seen order.
func (t *RunTrace) KnowledgeHitsCopy() []KnowledgeHit {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]KnowledgeHit, 0, len(t.order))
	for _, id := range t.order {
		if h := t.hits[id]; h != nil {
			out = append(out, *h)
		}
	}
	return out
}

// KnowledgeIDsCopy returns attributed knowledge ids (compat helper).
func (t *RunTrace) KnowledgeIDsCopy() []string {
	hits := t.KnowledgeHitsCopy()
	if len(hits) == 0 {
		return nil
	}
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.ID
	}
	return out
}

func vectorScoreFromDocMeta(d *schema.Document) float64 {
	if d == nil || d.MetaData == nil {
		return 0
	}
	v, ok := d.MetaData["vector_score"]
	if !ok {
		// Fall back to fused score only when vector cosine is absent.
		v, ok = d.MetaData["score"]
		if !ok {
			return 0
		}
	}
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	default:
		return 0
	}
}
