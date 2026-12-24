package retrieval

import (
	"context"
	"fmt"

	"gratia/internal/metrics"
	"gratia/internal/repository/vectorrepo"

	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

type Embedder interface {
	Embed(ctx context.Context, text string) (pgvector.Vector, error)
	EmbedBatch(ctx context.Context, texts []string) ([]pgvector.Vector, error)
}

// EinoHybridRetriever runs a hybrid (vector + trigram) search and (when
// configured) applies a Reranker over the candidate pool. The retrieval
// flow is:
//
//  1. embed(query)
//  2. vectorrepo.SearchHybridChunks(ctx, emb, model, knowledgeIDs, query, candidateK)
//  3. if reranker != nil && candidateK > topK: reranker.Rerank(ctx, q, docs, topK)
//     on error, fall back to topK by RRF score (degraded mode)
//  4. return topK docs
//
// candidateK defaults to 2× topK (preserves prior pool sizing). When a
// reranker is configured, callers are expected to set topK to a smaller
// final value (e.g. 5) and candidateK to the wider pool (e.g. 50) so
// the reranker has signal to work with.
type EinoHybridRetriever struct {
	vectors        *vectorrepo.VectorRepo
	embedder       Embedder
	defaultTopK    int
	candidateK     int
	embeddingModel string
	knowledgeIDs    []uuid.UUID
	allowedGroupIDs []uuid.UUID
	bypassDocACL    bool
	reranker        Reranker
}

type HybridRetrieverOptions struct {
	Vectors        *vectorrepo.VectorRepo
	Embedder       Embedder
	EmbeddingModel string
	KnowledgeIDs    []uuid.UUID
	AllowedGroupIDs []uuid.UUID
	BypassDocACL    bool
	TopK            int
	// CandidateK is the wider pre-rerank pool. Defaults to 2× TopK when
	// Reranker is nil and to 5× TopK when Reranker is set, capped at 100.
	CandidateK int
	// Reranker, when non-nil, scores candidates and keeps top TopK.
	Reranker Reranker
}

func NewEinoHybridRetrieverWithOptions(opts HybridRetrieverOptions) (*EinoHybridRetriever, error) {
	if opts.Vectors == nil {
		return nil, fmt.Errorf("vector repository required")
	}
	if opts.Embedder == nil {
		return nil, fmt.Errorf("embedder required")
	}
	topK := opts.TopK
	if topK <= 0 {
		topK = 10
	}
	candidateK := opts.CandidateK
	if candidateK <= 0 {
		if opts.Reranker != nil {
			candidateK = topK * 5
		} else {
			candidateK = topK * 2
		}
	}
	if candidateK > 100 {
		candidateK = 100
	}
	if candidateK < topK {
		candidateK = topK
	}
	return &EinoHybridRetriever{
		vectors:        opts.Vectors,
		embedder:       opts.Embedder,
		defaultTopK:    topK,
		candidateK:     candidateK,
		embeddingModel: opts.EmbeddingModel,
		knowledgeIDs:    opts.KnowledgeIDs,
		allowedGroupIDs: opts.AllowedGroupIDs,
		bypassDocACL:    opts.BypassDocACL,
		reranker:        opts.Reranker,
	}, nil
}

func NewEinoHybridRetriever(vectors *vectorrepo.VectorRepo, embedder Embedder, embeddingModel string, knowledgeIDs []uuid.UUID) (*EinoHybridRetriever, error) {
	return NewEinoHybridRetrieverWithOptions(HybridRetrieverOptions{
		Vectors:        vectors,
		Embedder:       embedder,
		EmbeddingModel: embeddingModel,
		KnowledgeIDs:   knowledgeIDs,
		TopK:           10,
	})
}

// SetReranker attaches (or detaches) a Reranker post-construction. Useful
// for wiring it from app_settings at startup.
func (e *EinoHybridRetriever) SetReranker(r Reranker) {
	if e == nil {
		return
	}
	e.reranker = r
}

// CandidatePoolSize returns the pre-rerank hybrid pool width (topK multiplier).
func (e *EinoHybridRetriever) CandidatePoolSize() int {
	if e == nil {
		return 0
	}
	return e.candidateK
}

func (e *EinoHybridRetriever) Retrieve(ctx context.Context, query string, opts ...retriever.Option) ([]*schema.Document, error) {
	if e == nil {
		return nil, fmt.Errorf("retriever not configured")
	}
	if e.embedder == nil || e.vectors == nil {
		return nil, fmt.Errorf("retriever not fully configured")
	}

	metrics.AddRetrievalRequest()

	options := retriever.GetCommonOptions(&retriever.Options{TopK: &e.defaultTopK}, opts...)
	topK := e.defaultTopK
	if options.TopK != nil {
		topK = *options.TopK
	}

	candidateK := e.candidateK
	if topK > candidateK {
		candidateK = topK
	}

	emb, err := e.embedder.Embed(ctx, query)
	if err != nil {
		metrics.AddRetrievalError()
		return nil, fmt.Errorf("embed query: %w", err)
	}

	var knowledgeFilter []uuid.UUID
	if len(e.knowledgeIDs) > 0 {
		knowledgeFilter = e.knowledgeIDs
	}

	chunks, err := e.vectors.SearchHybridChunksWithDocACL(ctx, emb, e.embeddingModel, knowledgeFilter, query, candidateK, e.allowedGroupIDs, e.bypassDocACL)
	if err != nil {
		metrics.AddRetrievalError()
		return nil, fmt.Errorf("search hybrid: %w", err)
	}

	docs := make([]*schema.Document, 0, len(chunks))
	for _, c := range chunks {
		meta := map[string]any{
			"knowledge_id": c.KnowledgeID.String(),
			"score":        c.Score,
			"vector_score": c.VectorScore,
		}
		if c.DocumentID.Valid {
			meta["document_id"] = c.DocumentID.UUID.String()
		}
		if c.FileName != "" {
			meta["file_name"] = c.FileName
		}
		if c.SourceURI != "" {
			meta["source_uri"] = c.SourceURI
		}
		docs = append(docs, &schema.Document{
			ID:       c.ID.String(),
			Content:  c.Content,
			MetaData: meta,
		})
	}

	if e.reranker != nil && len(docs) > topK {
		metrics.AddRerankerRequest()
		reranked, rErr := e.reranker.Rerank(ctx, query, docs, topK)
		if rErr != nil {
			metrics.AddRerankerError()
			metrics.AddRerankerDegraded()
			// Degraded mode: fall back to topK by RRF score.
			SortByScoreDesc(docs)
			if topK < len(docs) {
				docs = docs[:topK]
			}
		} else {
			docs = reranked
		}
	} else if len(docs) > topK {
		SortByScoreDesc(docs)
		docs = docs[:topK]
	}

	metrics.ObserveRetrievalDocs(candidateK, len(docs))
	return docs, nil
}
