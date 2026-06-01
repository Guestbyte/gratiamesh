package embedding

import (
	"context"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/repository/vectorrepo"

	"github.com/google/uuid"
)

// IndexKnowledgeChunks embeds all chunks for a knowledge base and stores vectors.
func IndexKnowledgeChunks(ctx context.Context, q *db.Queries, vec *vectorrepo.VectorRepo, embedder *llmgateway.BifrostEmbedder, knowledgeID uuid.UUID, embeddingModel string) error {
	if embedder == nil {
		return fmt.Errorf("embedder not configured")
	}
	chunks, err := q.ListChunksByKnowledgeID(ctx, knowledgeID)
	if err != nil {
		return fmt.Errorf("list chunks: %w", err)
	}
	if len(chunks) == 0 {
		return nil
	}

	texts := make([]string, len(chunks))
	ids := make([]uuid.UUID, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Content
		ids[i] = c.ID
	}

	vectors, err := embedder.EmbedBatch(ctx, texts)
	if err != nil {
		return fmt.Errorf("embed batch: %w", err)
	}
	if err := vec.BulkUpsertEmbeddings(ctx, ids, embeddingModel, vectors); err != nil {
		return fmt.Errorf("upsert embeddings: %w", err)
	}
	return nil
}

// DefaultEmbeddingModel reads app settings or falls back.
func DefaultEmbeddingModel(ctx context.Context, q *db.Queries) string {
	settings, err := q.GetAppSettings(ctx)
	if err == nil && settings.CurrentEmbeddingModel.Valid && settings.CurrentEmbeddingModel.String != "" {
		return settings.CurrentEmbeddingModel.String
	}
	return "openai/text-embedding-3-small/1536"
}

// NewEmbedderFromGateway builds a Bifrost embedder for the given model id string.
func NewEmbedderFromGateway(model string) *llmgateway.BifrostEmbedder {
	return llmgateway.NewBifrostEmbedderFromBase(llmgateway.BifrostHTTPBase(), model)
}
