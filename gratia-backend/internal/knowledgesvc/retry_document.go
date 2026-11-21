package knowledgesvc

import (
	"context"
	"fmt"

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
	if IsKnowledgeIndexActive(k) && owner != IndexOwnerS3Sync && owner != IndexOwnerDriveSync && owner != IndexOwnerGitSync && owner != IndexOwnerWebSync && owner != IndexOwnerMicrosoft365Sync && owner != IndexOwnerAzureBlobSync && owner != IndexOwnerSFTPSync {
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
		return ErrDocumentNotFound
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
