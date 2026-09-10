package jobs

import (
	"context"

	"gratia/internal/db"
	"gratia/internal/jobqueue"
)

// EnqueueReturning enqueues a background job and returns the created row.
func EnqueueReturning(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32) (db.GratiaBackgroundJob, error) {
	return jobqueue.EnqueueReturning(ctx, q, kind, args, maxAttempts)
}
