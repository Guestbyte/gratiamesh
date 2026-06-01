package retrieval

import (
	"context"
	"fmt"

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

type EinoHybridRetriever struct {
	vectors        *vectorrepo.VectorRepo
	embedder       Embedder
	defaultTopK    int
	embeddingModel string
	knowledgeIDs   []uuid.UUID
}

func NewEinoHybridRetriever(vectors *vectorrepo.VectorRepo, embedder Embedder, embeddingModel string, knowledgeIDs []uuid.UUID) (*EinoHybridRetriever, error) {
	if vectors == nil {
		return nil, fmt.Errorf("vector repository required")
	}
	if embedder == nil {
		return nil, fmt.Errorf("embedder required")
	}
	var filter []uuid.UUID
	if len(knowledgeIDs) > 0 {
		filter = knowledgeIDs
	}
	return &EinoHybridRetriever{
		vectors:        vectors,
		embedder:       embedder,
		defaultTopK:    10,
		embeddingModel: embeddingModel,
		knowledgeIDs:   filter,
	}, nil
}

func (e *EinoHybridRetriever) Retrieve(ctx context.Context, query string, opts ...retriever.Option) ([]*schema.Document, error) {
	if e == nil {
		return nil, fmt.Errorf("retriever not configured")
	}
	if e.embedder == nil || e.vectors == nil {
		return nil, fmt.Errorf("retriever not fully configured")
	}

	options := retriever.GetCommonOptions(&retriever.Options{TopK: &e.defaultTopK}, opts...)
	topK := e.defaultTopK
	if options.TopK != nil {
		topK = *options.TopK
	}

	emb, err := e.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	var knowledgeFilter []uuid.UUID
	if len(e.knowledgeIDs) > 0 {
		knowledgeFilter = e.knowledgeIDs
	}

	chunks, err := e.vectors.SearchHybridChunks(ctx, emb, e.embeddingModel, knowledgeFilter, query, topK)
	if err != nil {
		return nil, fmt.Errorf("search hybrid: %w", err)
	}

	docs := make([]*schema.Document, 0, len(chunks))
	for _, c := range chunks {
		docs = append(docs, &schema.Document{
			ID:      c.ID.String(),
			Content: c.Content,
			MetaData: map[string]any{
				"knowledge_id": c.KnowledgeID.String(),
				"score":        c.Score,
			},
		})
	}
	return docs, nil
}
