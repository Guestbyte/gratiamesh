package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// SyncFromSFTP enqueues an SFTP sync job (manual/API).
func SyncFromSFTP(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) (*SyncSFTPResult, error) {
	if err := EnqueueKnowledgeSFTPSync(ctx, q, knowledgeID, trigger); err != nil {
		return nil, err
	}
	return &SyncSFTPResult{Requeued: true, Enqueued: 0}, nil
}
