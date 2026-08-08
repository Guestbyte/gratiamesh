package knowledgesvc

import (
	"context"
	"fmt"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// RetryDocumentIngest re-queues background ingest for a stuck or failed document.
func RetryDocumentIngest(ctx context.Context, q *db.Queries, knowledgeID, docID uuid.UUID) error {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return err
	}
	owner := pgText(k.IndexLockOwner)
	if IsKnowledgeIndexActive(k) && owner != IndexOwnerS3Sync && owner != IndexOwnerDriveSync && owner != IndexOwnerGitSync && owner != IndexOwnerWebSync && owner != IndexOwnerMicrosoft365Sync {
		RecordIndexRunSkipped(ctx, q, knowledgeID, IndexTriggerRetry, ErrIndexInProgress.Error())
		return ErrIndexInProgress
	}
	if !IsKnowledgeIndexActive(k) {
		active, err := KnowledgeIndexRunActive(ctx, q, knowledgeID)
		if err != nil {
			return err
		}
		if active {
			RecordIndexRunSkipped(ctx, q, knowledgeID, IndexTriggerRetry, ErrIndexInProgress.Error())
			return ErrIndexInProgress
		}
	}

	doc, err := q.GetKnowledgeDocumentByID(ctx, docID)
	if err != nil {
		return err
	}
	if doc.KnowledgeID != knowledgeID {
		return fmt.Errorf("not found")
	}
	switch doc.Status {
	case "error", "pending", "extracting", "embedding", "chunking":
	default:
		return fmt.Errorf("document status %q cannot be retried", doc.Status)
	}
	clearText := doc.Status == "error"
	if err := q.ResetKnowledgeDocumentForIngest(ctx, db.ResetKnowledgeDocumentForIngestParams{
		ID:             docID,
		ClearExtracted: clearText,
	}); err != nil {
		return err
	}
	return EnqueueDocumentIngest(ctx, q, docID)
}

const ingestJobMaxAttempts int32 = 5

// EnqueueDocumentIngest schedules extraction + reindex for one document on the
// background worker (IngestKnowledgeDocumentJob). Callers that accept uploads
// MUST use this instead of IngestDocument so the API stays non-blocking.
func EnqueueDocumentIngest(ctx context.Context, q *db.Queries, docID uuid.UUID) error {
	return enqueueBackgroundJob(ctx, q, jobKindIngestKnowledgeDocument, map[string]uuid.UUID{
		"document_id": docID,
	}, ingestJobMaxAttempts, time.Time{})
}
