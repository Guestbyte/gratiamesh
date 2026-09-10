package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// SyncFromDrive enqueues asynchronous Drive sync (list, ingest jobs, tombstone).
func SyncFromDrive(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) (*SyncDriveResult, error) {
	if err := EnqueueKnowledgeDriveSync(ctx, q, knowledgeID, trigger); err != nil {
		return nil, err
	}
	return &SyncDriveResult{Requeued: true, Enqueued: 0}, nil
}
