package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// SyncFromS3Prefix enqueues asynchronous S3 sync (list, ingest jobs, tombstone).
func SyncFromS3Prefix(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, _ int, trigger string) (*SyncS3Result, error) {
	if err := EnqueueKnowledgeS3Sync(ctx, q, knowledgeID, trigger); err != nil {
		return nil, err
	}
	return &SyncS3Result{Requeued: true, Enqueued: 0}, nil
}
