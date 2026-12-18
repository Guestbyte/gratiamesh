package knowledgesvc

import (
	"context"

	"gratia/internal/appsettings"
	"gratia/internal/db"
)

// ponytail: web crawl fallback batch stays 20; listing sources use 100. Cap lives in webcrawl_run (max 50).
func syncLimitsOrDefault(ctx context.Context, q *db.Queries, enqueueBatch int) appsettings.S3SyncLimits {
	limits, err := appsettings.ResolveKnowledgeSyncLimits(ctx, q)
	if err != nil {
		return appsettings.S3SyncLimits{MaxEnqueue: 5000, EnqueueBatch: enqueueBatch, MaxPending: 500}
	}
	return limits
}
