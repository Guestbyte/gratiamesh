package knowledgesvc

import (
	"context"
	"fmt"
	"log"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// ReextractKnowledge enqueues a fresh ingest job for every document in the
// knowledge collection. The admin typically calls this after switching
// extraction_mode so existing documents are re-processed by the new
// backend without waiting for the next scheduled sync.
//
// The function returns the number of jobs enqueued so the handler can
// answer 202 with the count. Errors are logged per document but do not
// abort the whole re-extraction; partial failures are surfaced via the
// background_jobs UI.
func ReextractKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (int, error) {
	docs, err := q.ListKnowledgeDocuments(ctx, knowledgeID)
	if err != nil {
		return 0, fmt.Errorf("reextract: list docs: %w", err)
	}
	if len(docs) == 0 {
		return 0, nil
	}
	enqueued := 0
	for _, doc := range docs {
		// Clear the existing text + status so the worker can re-run Tika /
		// internal stack from scratch. If the worker fails the document
		// will surface as `error` in the knowledge UI.
		if err := q.ResetKnowledgeDocumentForIngest(ctx, db.ResetKnowledgeDocumentForIngestParams{
			ID:             doc.ID,
			ClearExtracted: true,
		}); err != nil {
			log.Printf("[ReextractKnowledge] knowledge=%s doc=%s reset_err=%v", knowledgeID, doc.ID, err)
			continue
		}
		if err := EnqueueDocumentIngest(ctx, q, doc.ID); err != nil {
			log.Printf("[ReextractKnowledge] knowledge=%s doc=%s enqueue_err=%v", knowledgeID, doc.ID, err)
			continue
		}
		enqueued++
	}
	log.Printf("[ReextractKnowledge] knowledge=%s enqueued=%d total=%d elapsed=%s",
		knowledgeID, enqueued, len(docs), time.Since(time.Now()))
	return enqueued, nil
}
