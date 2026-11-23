package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// SyncFromAzureBlob enqueues asynchronous Azure Blob sync.
func SyncFromAzureBlob(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) (*SyncAzureBlobResult, error) {
	if err := EnqueueKnowledgeAzureBlobSync(ctx, q, knowledgeID, trigger); err != nil {
		return nil, err
	}
	return &SyncAzureBlobResult{Requeued: true, Enqueued: 0}, nil
}
