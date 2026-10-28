package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/llmgateway"
	"gratia/internal/repository/vectorrepo"

	"github.com/google/uuid"
)

// ReindexEmbeddingsWorker wipes and recomputes vectors for a knowledge after
// its embedding model changes. The job carries the requested model id, but
// the worker always re-resolves the canonical model from the knowledge spec
// to avoid a stale enqueue racing with a model swap.
type ReindexEmbeddingsWorker struct {
	Queries *db.Queries
	Gateway llmgateway.Gateway
}

func (w *ReindexEmbeddingsWorker) Work(ctx context.Context, job *Job) error {
	var args struct {
		KnowledgeID    uuid.UUID `json:"knowledge_id"`
		EmbeddingModel string    `json:"embedding_model"`
	}
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}

	spec, err := embedding.ResolveForKnowledgeID(ctx, w.Queries, args.KnowledgeID)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrPermanent, err)
	}
	model := spec.StorageKey
	if args.EmbeddingModel != "" && args.EmbeddingModel != model {
		log.Printf("[ReindexEmbeddings] job model %q overridden by knowledge spec %q", args.EmbeddingModel, model)
	}
	bifrostModel := spec.BifrostModel
	log.Printf("[ReindexEmbeddings] knowledge=%s model=%s attempt=%d/%d", args.KnowledgeID, model, job.Attempts, job.MaxAttempts)

	if args.KnowledgeID == uuid.Nil {
		return fmt.Errorf("%w: knowledge_id required", ErrPermanent)
	}
	if err := w.Queries.DeleteEmbeddingsByKnowledgeID(ctx, args.KnowledgeID); err != nil {
		return err
	}
	emb := embedding.NewEmbedderFromGateway(bifrostModel)
	if emb == nil || db.Pool == nil {
		return fmt.Errorf("embedder not available")
	}
	vec := vectorrepo.NewVectorRepo(db.Pool)
	if err := embedding.IndexKnowledgeChunks(ctx, w.Queries, vec, emb, args.KnowledgeID, model); err != nil {
		return err
	}
	row, err := w.Queries.GetAppSettings(ctx)
	if err != nil {
		return fmt.Errorf("hnsw after reindex: settings: %w", err)
	}
	if err := vectorrepo.EnsureForKnowledge(ctx, db.Pool, args.KnowledgeID, int(row.HnswM), int(row.HnswEfConstruction)); err != nil {
		return fmt.Errorf("hnsw after reindex: %w", err)
	}
	return nil
}
