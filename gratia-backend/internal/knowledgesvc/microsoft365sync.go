package knowledgesvc

import (
	"context"
	"strings"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// SyncFromMicrosoft365 enqueues asynchronous SharePoint sync.
func SyncFromMicrosoft365(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) (*SyncMicrosoft365Result, error) {
	if err := EnqueueKnowledgeMicrosoft365Sync(ctx, q, knowledgeID, trigger); err != nil {
		return nil, err
	}
	return &SyncMicrosoft365Result{}, nil
}

// EnqueueKnowledgeMicrosoft365Sync schedules a full SharePoint sync.
func EnqueueKnowledgeMicrosoft365Sync(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	if strings.TrimSpace(trigger) == "" {
		trigger = IndexTriggerMicrosoft365Sync
	}
	ReconcileStaleKnowledgeIndex(ctx, q, knowledgeID)
	active, err := KnowledgeIndexRunActive(ctx, q, knowledgeID)
	if err != nil {
		return err
	}
	if active {
		RecordIndexRunSkipped(ctx, q, knowledgeID, trigger, ErrIndexInProgress.Error())
		return ErrIndexInProgress
	}
	return finishEnqueueSync(ctx, knowledgeID, trigger, "microsoft365", enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeMicrosoft365, SyncMicrosoft365JobArgs{
		KnowledgeID: knowledgeID,
		Phase:       "list",
		Trigger:     trigger,
	}, 3, time.Time{}))
}
