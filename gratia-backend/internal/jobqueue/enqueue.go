package jobqueue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gratia/internal/db"
	"gratia/internal/jobcontrol"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const NotifyChannel = "gratia_background_jobs"

// EnqueueOpts tunes how a background job is enqueued.
type EnqueueOpts struct {
	At        time.Time // zero → now
	Priority  int16     // zero → DefaultPriority(kind)
	DedupeKey string    // non-empty → skip insert if equivalent job pending/running
}

func Enqueue(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32) error {
	return EnqueueWithOpts(ctx, q, kind, args, maxAttempts, EnqueueOpts{})
}

func EnqueueWithOpts(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32, opts EnqueueOpts) error {
	_, err := EnqueueReturningWithOpts(ctx, q, kind, args, maxAttempts, opts)
	return err
}

// EnqueueReturning enqueues a job and returns the created row (for linking job_id).
func EnqueueReturning(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32) (db.GratiaBackgroundJob, error) {
	return EnqueueReturningWithOpts(ctx, q, kind, args, maxAttempts, EnqueueOpts{})
}

func EnqueueAt(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32, at time.Time) error {
	return EnqueueWithOpts(ctx, q, kind, args, maxAttempts, EnqueueOpts{At: at})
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
	return EnqueueWithOpts(ctx, q, kind, args, maxAttempts, EnqueueOpts{At: at, Priority: priority})
}

// EnqueueReturningWithOpts enqueues using opts. When DedupeKey is set and an
// equivalent job is already pending/running, the insert is skipped and the
// returned row has ID == 0 (a deliberate no-op, not an error).
func EnqueueReturningWithOpts(
	ctx context.Context,
	q *db.Queries,
	kind string,
	args interface{},
	maxAttempts int32,
	opts EnqueueOpts,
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
	if !opts.At.IsZero() {
		sched = pgtype.Timestamptz{Time: opts.At.UTC(), Valid: true}
	}
	pri := pgtype.Int2{Int16: opts.Priority, Valid: true}

	if opts.DedupeKey == "" {
		return q.EnqueueBackgroundJob(ctx, db.EnqueueBackgroundJobParams{
			Kind:        kind,
			Args:        b,
			MaxAttempts: maxAttempts,
			ScheduledAt: sched,
			Priority:    pri,
		})
	}

	row, err := q.EnqueueBackgroundJobDedupe(ctx, db.EnqueueBackgroundJobDedupeParams{
		Kind:        kind,
		Args:        b,
		MaxAttempts: maxAttempts,
		ScheduledAt: sched,
		Priority:    pri,
		DedupeKey:   pgtype.Text{String: opts.DedupeKey, Valid: opts.DedupeKey != ""},
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			// Dedupe hit: an equivalent job is already pending/running. No-op.
			return zero, nil
		}
		return zero, fmt.Errorf("enqueue dedupe %s: %w", opts.DedupeKey, err)
	}
	return row, nil
}
