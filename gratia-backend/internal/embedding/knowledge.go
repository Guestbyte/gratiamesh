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

// NewEmbedderForLLM uses the provider upstream route when an embedding LLM row is known.
func NewEmbedderForLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM, modelID string) (*llmgateway.BifrostEmbedder, error) {
	return llmgateway.NewEmbedderForLLM(ctx, q, llm, modelID)
}

// NewEmbedderForKnowledge picks direct or Bifrost embedder from the collection's embedding LLM when set.
func NewEmbedderForKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, spec ModelSpec) (*llmgateway.BifrostEmbedder, error) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err == nil && k.EmbeddingLLMID.Valid {
		llm, lerr := q.GetLLMByID(ctx, k.EmbeddingLLMID.UUID)
		if lerr == nil {
			return NewEmbedderForLLM(ctx, q, llm, spec.BifrostModel)
		}
	}
	if emb, err := newEmbedderFromEnabledLLMs(ctx, q, spec); err == nil {
		return emb, nil
	}
	need, nerr := llmgateway.AnyProviderRequiresBifrost(ctx, q)
	if nerr == nil && !need {
		return nil, fmt.Errorf("embedder not configured: assign an embedding LLM to the collection or register an enabled embedding model")
	}
	emb := NewEmbedderFromGateway(spec.BifrostModel)
	if emb == nil {
		return nil, fmt.Errorf("embedder not configured")
	}
	return emb, nil
}

func newEmbedderFromEnabledLLMs(ctx context.Context, q *db.Queries, spec ModelSpec) (*llmgateway.BifrostEmbedder, error) {
	rows, err := q.ListLLMs(ctx)
	if err != nil {
		return nil, err
	}
	for _, llm := range rows {
		if !llm.Enabled {
			continue
		}
		if _, err := BifrostModelFromLLM(ctx, q, llm); err != nil {
			continue
		}
		emb, err := NewEmbedderForLLM(ctx, q, llm, spec.BifrostModel)
		if err == nil {
			return emb, nil
		}
	}
	return nil, fmt.Errorf("no enabled embedding LLM")
}
