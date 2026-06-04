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
