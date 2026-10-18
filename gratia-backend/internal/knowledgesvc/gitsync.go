package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// SyncFromGit enqueues asynchronous Git sync (clone, ingest jobs, tombstone).
func SyncFromGit(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) (*SyncGitResult, error) {
	if err := EnqueueKnowledgeGitSync(ctx, q, knowledgeID, trigger); err != nil {
		return nil, err
	}
	return &SyncGitResult{Requeued: true, Enqueued: 0}, nil
}
