package jobqueue

import (
	"context"
	"encoding/json"
	"time"

	"gratia/internal/db"
	"gratia/internal/jobcontrol"

	"github.com/jackc/pgx/v5/pgtype"
)

const NotifyChannel = "gratia_background_jobs"

func Enqueue(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32) error {
	_, err := EnqueueReturning(ctx, q, kind, args, maxAttempts)
	return err
}

// EnqueueReturning enqueues a job and returns the created row (for linking job_id).
func EnqueueReturning(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32) (db.GratiaBackgroundJob, error) {
	return EnqueueAtPriorityReturning(ctx, q, kind, args, maxAttempts, time.Time{}, DefaultPriority(kind))
}

func EnqueueAt(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32, at time.Time) error {
	_, err := EnqueueAtPriorityReturning(ctx, q, kind, args, maxAttempts, at, DefaultPriority(kind))
	return err
}

func EnqueueAtPriority(
	ctx context.Context,
	q *db.Queries,
	kind string,
	args interface{},
	maxAttempts int32,
	at time.Time,
	priority int16,
) error {
	_, err := EnqueueAtPriorityReturning(ctx, q, kind, args, maxAttempts, at, priority)
	return err
}

func EnqueueAtPriorityReturning(
	ctx context.Context,
	q *db.Queries,
	kind string,
	args interface{},
	maxAttempts int32,
	at time.Time,
	priority int16,
) (db.GratiaBackgroundJob, error) {
	var zero db.GratiaBackgroundJob
	if paused, err := jobcontrol.IsKindPaused(ctx, q, kind); err != nil {
		return zero, err
	} else if paused {
		return zero, jobcontrol.ErrKindPaused
	}
	b, err := json.Marshal(args)
	if err != nil {
		return zero, err
	}
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	sched := pgtype.Timestamptz{Valid: false}
	if !at.IsZero() {
		sched = pgtype.Timestamptz{Time: at.UTC(), Valid: true}
	}
	pri := pgtype.Int2{Int16: priority, Valid: true}
	return q.EnqueueBackgroundJob(ctx, db.EnqueueBackgroundJobParams{
		Kind:        kind,
		Args:        b,
		MaxAttempts: maxAttempts,
		ScheduledAt: sched,
		Priority:    pri,
	})
}
