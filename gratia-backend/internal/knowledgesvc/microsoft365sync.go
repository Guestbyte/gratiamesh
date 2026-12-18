package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// SyncFromMicrosoft365 enqueues asynchronous SharePoint sync.
func SyncFromMicrosoft365(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) (*SyncMicrosoft365Result, error) {
	if err := EnqueueKnowledgeMicrosoft365Sync(ctx, q, knowledgeID, trigger); err != nil {
		return nil, err
	}
	return &SyncMicrosoft365Result{Requeued: true, Enqueued: 0}, nil
}

// EnqueueKnowledgeMicrosoft365Sync schedules a full SharePoint sync.
func EnqueueKnowledgeMicrosoft365Sync(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	trigger = defaultSyncTrigger(trigger, IndexTriggerMicrosoft365Sync)
	return enqueueKnowledgeSync(ctx, q, knowledgeID, trigger, "microsoft365", jobKindSyncKnowledgeMicrosoft365, SyncMicrosoft365JobArgs{
		KnowledgeID: knowledgeID,
		Phase:       "list",
		Trigger:     trigger,
	})
}
