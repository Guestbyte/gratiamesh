package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
)

// IngestKnowledgeDocumentWorker runs extraction + chunking + embedding for one
// document on the worker role (never on the API request path).
type IngestKnowledgeDocumentWorker struct {
	Queries *db.Queries
}

func (w *IngestKnowledgeDocumentWorker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.IngestDocumentJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	if args.DocumentID == uuid.Nil {
		return fmt.Errorf("%w: document_id required", ErrPermanent)
	}
	start := time.Now()
	log.Printf("[IngestKnowledgeDocument] START job_id=%d document_id=%s skip_ocr=%v attempt=%d/%d",
		job.ID, args.DocumentID, args.SkipOCR, job.Attempts, job.MaxAttempts)
	if err := knowledgesvc.IngestDocumentWithOpts(ctx, w.Queries, args.DocumentID, knowledgesvc.IngestOptions{
		SkipOCR: args.SkipOCR,
	}); err != nil {
		log.Printf("[IngestKnowledgeDocument] END job_id=%d document_id=%s err=%v elapsed=%s",
			job.ID, args.DocumentID, err, time.Since(start).Round(time.Millisecond))
		return err
	}
	log.Printf("[IngestKnowledgeDocument] END job_id=%d document_id=%s ok elapsed=%s",
		job.ID, args.DocumentID, time.Since(start).Round(time.Millisecond))
	return nil
}
