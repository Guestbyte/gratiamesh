package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
)

// ReindexKnowledgeWorker rebuilds chunks + embeddings for one collection on the worker.
type ReindexKnowledgeWorker struct {
	Queries *db.Queries
}

func (w *ReindexKnowledgeWorker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.ReindexKnowledgeJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	if args.KnowledgeID == uuid.Nil {
		return fmt.Errorf("%w: knowledge_id required", ErrPermanent)
	}
	start := time.Now()
	log.Printf("[ReindexKnowledge] START job_id=%d knowledge_id=%s trigger=%s attempt=%d/%d",
		job.ID, args.KnowledgeID, args.Trigger, job.Attempts, job.MaxAttempts)
	res, err := knowledgesvc.ReindexKnowledge(ctx, w.Queries, args.KnowledgeID)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			log.Printf("[ReindexKnowledge] SKIP job_id=%d knowledge_id=%s already in progress",
				job.ID, args.KnowledgeID)
			return fmt.Errorf("%w: %w", ErrPermanent, err)
		}
		log.Printf("[ReindexKnowledge] END job_id=%d knowledge_id=%s err=%v elapsed=%s",
			job.ID, args.KnowledgeID, err, time.Since(start).Round(time.Millisecond))
		return err
	}
	log.Printf("[ReindexKnowledge] END job_id=%d knowledge_id=%s docs=%d chunks=%d status=%s embedding_error=%q elapsed=%s",
		job.ID, args.KnowledgeID, res.Documents, res.Chunks, res.Status, res.EmbeddingError,
		time.Since(start).Round(time.Millisecond))
	return nil
}
