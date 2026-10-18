package jobs

import (
	"context"
	"fmt"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// EnqueueEvalRun enqueues EvalRunJob and attaches background_jobs.id onto the eval run.
func EnqueueEvalRun(ctx context.Context, q *db.Queries, runID uuid.UUID) error {
	if q == nil {
		return fmt.Errorf("nil queries")
	}
	job, err := EnqueueReturning(ctx, q, KindEvalRun, EvalRunJobArgs{RunID: runID.String()}, 3)
	if err != nil {
		return err
	}
	_, err = q.AttachEvalRunJobID(ctx, db.AttachEvalRunJobIDParams{
		ID:    runID,
		JobID: pgtype.Int8{Int64: job.ID, Valid: true},
	})
	return err
}
