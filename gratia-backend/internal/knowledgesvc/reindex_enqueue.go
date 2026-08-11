package knowledgesvc

import (
	"context"
	"fmt"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

const (
	jobKindReindexKnowledge = "ReindexKnowledgeJob"
	reindexJobMaxAttempts   = int32(3)
)

// ReindexKnowledgeJobArgs is stored on ReindexKnowledgeJob.
type ReindexKnowledgeJobArgs struct {
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	Trigger     string    `json:"trigger,omitempty"` // manual | embedding_change | document_delete
}

// EnqueueKnowledgeReindex schedules a full chunk+embedding rebuild on the worker.
// Returns ErrIndexInProgress when a reindex/sync/ingest is already active for the collection.
func EnqueueKnowledgeReindex(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	if knowledgeID == uuid.Nil {
		return fmt.Errorf("knowledge_id required")
	}
	active, err := KnowledgeIndexRunActive(ctx, q, knowledgeID)
	if err != nil {
		return err
	}
	if active {
		return ErrIndexInProgress
	}
	pending, err := q.CountPendingReindexJobsForKnowledge(ctx, knowledgeID)
	if err != nil {
		return err
	}
	if pending > 0 {
		return ErrIndexInProgress
	}
	if trigger == "" {
		trigger = "manual"
	}
	return enqueueBackgroundJob(ctx, q, jobKindReindexKnowledge, ReindexKnowledgeJobArgs{
		KnowledgeID: knowledgeID,
		Trigger:     trigger,
	}, reindexJobMaxAttempts, time.Time{})
}

// EnsureKnowledgeReindexQueued enqueues a reindex if none is already pending.
// Unlike EnqueueKnowledgeReindex it does not refuse when the collection index
// lock is held — used after ingest extracted text but lost the reindex race.
func EnsureKnowledgeReindexQueued(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	if knowledgeID == uuid.Nil {
		return fmt.Errorf("knowledge_id required")
	}
	pending, err := q.CountPendingReindexJobsForKnowledge(ctx, knowledgeID)
	if err != nil {
		return err
	}
	if pending > 0 {
		return nil
	}
	if trigger == "" {
		trigger = "manual"
	}
	return enqueueBackgroundJob(ctx, q, jobKindReindexKnowledge, ReindexKnowledgeJobArgs{
		KnowledgeID: knowledgeID,
		Trigger:     trigger,
	}, reindexJobMaxAttempts, time.Time{})
}
