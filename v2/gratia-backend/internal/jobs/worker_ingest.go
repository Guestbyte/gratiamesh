package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/extraction"
	"gratia/internal/repository/vectorrepo"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// IngestKnowledgeWorker drives the document → chunk → embedding pipeline.
// The embedding phase is best-effort: a failure there is logged but does
// not fail the job, so the chunks remain queryable via trigram search.
type IngestKnowledgeWorker struct {
	Queries *db.Queries
}

func (w *IngestKnowledgeWorker) Work(ctx context.Context, job *Job) error {
	var args struct {
		KnowledgeID uuid.UUID `json:"knowledge_id"`
	}
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}

	log.Printf("[IngestKnowledge] knowledge_id=%s attempt=%d/%d", args.KnowledgeID, job.Attempts, job.MaxAttempts)

	k, err := w.Queries.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return fmt.Errorf("get knowledge: %w", err)
	}

	if k.Status == "ready" {
		return nil
	}

	if err := w.Queries.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{
		ID:     args.KnowledgeID,
		Status: "extracting",
	}); err != nil {
		return err
	}

	if !k.ExtractedText.Valid || k.ExtractedText.String == "" {
		if err := w.Queries.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
			ID:        args.KnowledgeID,
			LastError: pgtype.Text{String: "no extracted text available", Valid: true},
		}); err != nil {
			return err
		}
		return fmt.Errorf("%w: no extracted text", ErrPermanent)
	}

	chunks := extraction.Chunk(k.ExtractedText.String, 800, 100)
	for i, chunkText := range chunks {
		_, err := w.Queries.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: args.KnowledgeID,
			Ord:         int32(i),
			Content:     chunkText,
			CharCount:   int32(len(chunkText)),
		})
		if err != nil {
			_ = w.Queries.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
				ID:        args.KnowledgeID,
				LastError: pgtype.Text{String: fmt.Sprintf("chunk %d: %v", i, err), Valid: true},
			})
			return err
		}
	}

	if err := w.Queries.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{
		ID:     args.KnowledgeID,
		Status: "ready",
	}); err != nil {
		return err
	}

	spec, specErr := embedding.ResolveForKnowledgeID(ctx, w.Queries, args.KnowledgeID)
	if specErr == nil {
		emb := embedding.NewEmbedderFromGateway(spec.BifrostModel)
		if emb != nil && db.Pool != nil {
			vec := vectorrepo.NewVectorRepo(db.Pool)
			if err := embedding.IndexKnowledgeChunks(ctx, w.Queries, vec, emb, args.KnowledgeID, spec.StorageKey); err != nil {
				log.Printf("[IngestKnowledge] embedding warning: %v", err)
			}
		}
	}

	log.Printf("[IngestKnowledge] completed knowledge_id=%s chunks=%d", args.KnowledgeID, len(chunks))
	return nil
}
