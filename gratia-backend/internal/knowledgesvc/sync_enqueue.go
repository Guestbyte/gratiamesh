package knowledgesvc

import (
	"context"
	"strings"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

func defaultSyncTrigger(trigger, fallback string) string {
	if strings.TrimSpace(trigger) == "" {
		return fallback
	}
	return trigger
}

func guardKnowledgeSyncEnqueue(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	ReconcileStaleKnowledgeIndex(ctx, q, knowledgeID)
	active, err := KnowledgeIndexRunActive(ctx, q, knowledgeID)
	if err != nil {
		return err
	}
	if active {
		RecordIndexRunSkipped(ctx, q, knowledgeID, trigger, ErrIndexInProgress.Error())
		return ErrIndexInProgress
	}
	return nil
}

// enqueueKnowledgeSync rejects an overlapping index run, then queues the source job.
func enqueueKnowledgeSync(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger, source, kind string, args any) error {
	if err := guardKnowledgeSyncEnqueue(ctx, q, knowledgeID, trigger); err != nil {
		return err
	}
	return finishEnqueueSync(ctx, knowledgeID, trigger, source, enqueueBackgroundJob(ctx, q, kind, args, 3, time.Time{}))
}
