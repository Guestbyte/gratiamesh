package jobs

import (
	"context"
	"time"

	"gratia/internal/db"
	"gratia/internal/jobqueue"
)

const NotifyChannel = jobqueue.NotifyChannel

func Enqueue(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32) error {
	return jobqueue.Enqueue(ctx, q, kind, args, maxAttempts)
}

func EnqueueAt(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32, at time.Time) error {
	return jobqueue.EnqueueAt(ctx, q, kind, args, maxAttempts, at)
}

// EnqueueWithOpts passes through jobqueue.EnqueueWithOpts (DedupeKey, At,
// Priority) so periodic schedulers can avoid enqueueing equivalent jobs.
func EnqueueWithOpts(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32, opts jobqueue.EnqueueOpts) error {
	return jobqueue.EnqueueWithOpts(ctx, q, kind, args, maxAttempts, opts)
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
	return jobqueue.EnqueueAtPriority(ctx, q, kind, args, maxAttempts, at, priority)
}
