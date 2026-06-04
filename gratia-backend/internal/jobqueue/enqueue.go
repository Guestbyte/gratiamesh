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
	return EnqueueAt(ctx, q, kind, args, maxAttempts, time.Time{})
}

func EnqueueAt(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32, at time.Time) error {
	return EnqueueAtPriority(ctx, q, kind, args, maxAttempts, at, DefaultPriority(kind))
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
	if paused, err := jobcontrol.IsKindPaused(ctx, q, kind); err != nil {
		return err
	} else if paused {
		return jobcontrol.ErrKindPaused
	}
	b, err := json.Marshal(args)
	if err != nil {
		return err
	}
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	sched := pgtype.Timestamptz{Valid: false}
	if !at.IsZero() {
		sched = pgtype.Timestamptz{Time: at.UTC(), Valid: true}
	}
	pri := pgtype.Int2{Int16: priority, Valid: true}
	_, err = q.EnqueueBackgroundJob(ctx, db.EnqueueBackgroundJobParams{
		Kind:        kind,
		Args:        b,
		MaxAttempts: maxAttempts,
		ScheduledAt: sched,
		Priority:    pri,
	})
	return err
}
