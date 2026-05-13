package retrieval

import (
	"context"
	"fmt"

	"gratia/internal/repository/vectorrepo"

	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"github.com/pgvector/pgvector-go"
)

type Embedder interface {
	Embed(ctx context.Context, text string) (pgvector.Vector, error)
	EmbedBatch(ctx context.Context, texts []string) ([]pgvector.Vector, error)
}

type EinoHybridRetriever struct {
	vectors      *vectorrepo.VectorRepo
	embedder     Embedder
	defaultTopK  int
	embeddingModel string
}

func NewEinoHybridRetriever(vectors *vectorrepo.VectorRepo, embedder Embedder, embeddingModel string) *EinoHybridRetriever {
	return &EinoHybridRetriever{
		vectors:        vectors,
		embedder:       embedder,
		defaultTopK:    10,
		embeddingModel: embeddingModel,
	}
}

func (e *EinoHybridRetriever) Retrieve(ctx context.Context, query string, opts ...retriever.Option) ([]*schema.Document, error) {
	options := retriever.GetCommonOptions(&retriever.Options{TopK: &e.defaultTopK}, opts...)
	topK := e.defaultTopK
	if options.TopK != nil {
		topK = *options.TopK
	}

	emb, err := e.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	chunks, err := e.vectors.SearchHybridChunks(ctx, emb, e.embeddingModel, nil, query, topK)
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
