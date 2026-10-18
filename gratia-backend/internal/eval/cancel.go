package eval

import (
	"context"
	"errors"
	"fmt"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ErrRunNotCancellable is returned when the eval run is not pending/running.
var ErrRunNotCancellable = errors.New("eval run cannot be cancelled in its current state")

// CancelRun marks an eval run cancelled and best-effort cancels its background job.
// The worker stops between cases when it observes status=cancelled; partial results remain.
func CancelRun(ctx context.Context, q *db.Queries, runID uuid.UUID) (db.GratiaEvalRun, error) {
	if q == nil {
		return db.GratiaEvalRun{}, fmt.Errorf("nil queries")
	}
	run, err := q.MarkEvalRunCancelled(ctx, db.MarkEvalRunCancelledParams{
		ID:           runID,
		ErrorMessage: pgtype.Text{String: "cancelled by user", Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			cur, gerr := q.GetEvalRunByID(ctx, runID)
			if gerr != nil {
				if errors.Is(gerr, pgx.ErrNoRows) {
					return db.GratiaEvalRun{}, fmt.Errorf("eval run not found: %w", gerr)
				}
				return db.GratiaEvalRun{}, gerr
			}
			return cur, fmt.Errorf("%w: status=%s", ErrRunNotCancellable, cur.Status)
		}
		return db.GratiaEvalRun{}, err
	}

	jobID := run.JobID
	if !jobID.Valid {
		if job, jerr := q.FindEvalRunBackgroundJob(ctx, runID.String()); jerr == nil {
			jobID = pgtype.Int8{Int64: job.ID, Valid: true}
			_, _ = q.AttachEvalRunJobID(ctx, db.AttachEvalRunJobIDParams{
				ID:    runID,
				JobID: jobID,
			})
		}
	}
	if jobID.Valid {
		_, _ = q.CancelBackgroundJob(ctx, jobID.Int64)
	}
	return run, nil
}
