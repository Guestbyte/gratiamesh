package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/eval/promptimprove"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// PromptImproveJobArgs is the JSON payload for PromptImproveJob.
type PromptImproveJobArgs struct {
	ImproveID string `json:"improve_id"`
}

// PromptImproveWorker runs eval-driven prompt auto-improve cycles.
type PromptImproveWorker struct {
	Queries *db.Queries
}

func (w *PromptImproveWorker) Work(ctx context.Context, job *Job) error {
	var args PromptImproveJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	id, err := uuid.Parse(args.ImproveID)
	if err != nil || id == uuid.Nil {
		return fmt.Errorf("%w: improve_id required", ErrPermanent)
	}
	log.Printf("[PromptImprove] job_id=%d improve_id=%s attempt=%d/%d", job.ID, id, job.Attempts, job.MaxAttempts)

	exec := &promptimprove.RunExecutor{Queries: w.Queries, JobID: job.ID}
	err = exec.Execute(ctx, id)
	if err == nil {
		log.Printf("[PromptImprove] completed improve_id=%s", id)
		return nil
	}
	if errors.Is(err, promptimprove.ErrPermanent) {
		return fmt.Errorf("%w: %v", ErrPermanent, err)
	}
	return err
}

// EnqueuePromptImprove enqueues PromptImproveJob and attaches background job id.
func EnqueuePromptImprove(ctx context.Context, q *db.Queries, improveID uuid.UUID) error {
	if q == nil {
		return fmt.Errorf("nil queries")
	}
	job, err := EnqueueReturning(ctx, q, KindPromptImprove, PromptImproveJobArgs{ImproveID: improveID.String()}, 2)
	if err != nil {
		return err
	}
	_, err = q.AttachEvalPromptImproveJobID(ctx, db.AttachEvalPromptImproveJobIDParams{
		ID:    improveID,
		JobID: pgtype.Int8{Int64: job.ID, Valid: true},
	})
	return err
}
