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
// Embeddings are upserted per Bifrost batch so a mid-run failure still leaves
// partial coverage (status stays degraded until embCount >= chunkCount).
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

	batchSize := llmgateway.EmbedBatchSize
	for start := 0; start < len(chunks); start += batchSize {
		end := start + batchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		texts := make([]string, end-start)
		ids := make([]uuid.UUID, end-start)
		for i, c := range chunks[start:end] {
			texts[i] = c.Content
			ids[i] = c.ID
		}
		vectors, err := embedder.EmbedBatch(ctx, texts)
		if err != nil {
			return fmt.Errorf("embed batch: %w", err)
		}
		if err := vec.BulkUpsertEmbeddings(ctx, knowledgeID, ids, embeddingModel, vectors); err != nil {
			return fmt.Errorf("upsert embeddings: %w", err)
		}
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
