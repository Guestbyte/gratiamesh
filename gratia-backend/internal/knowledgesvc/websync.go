package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// SyncFromWeb enqueues asynchronous web crawl (fetch, ingest jobs, tombstone).
func SyncFromWeb(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) (*SyncWebResult, error) {
	if err := EnqueueKnowledgeWebSync(ctx, q, knowledgeID, trigger); err != nil {
		return nil, err
	}
	return &SyncWebResult{Requeued: true, Enqueued: 0}, nil
}
