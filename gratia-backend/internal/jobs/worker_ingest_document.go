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

// IngestKnowledgeDocumentWorker runs Tika + embedding for one document.
type IngestKnowledgeDocumentWorker struct {
	Queries *db.Queries
}

func (w *IngestKnowledgeDocumentWorker) Work(ctx context.Context, job *Job) error {
	var args struct {
		DocumentID uuid.UUID `json:"document_id"`
	}
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	if args.DocumentID == uuid.Nil {
		return fmt.Errorf("%w: document_id required", ErrPermanent)
	}
	start := time.Now()
	if err := knowledgesvc.IngestDocument(ctx, w.Queries, args.DocumentID); err != nil {
		log.Printf("[IngestKnowledgeDocument] job_id=%d document_id=%s err=%v elapsed=%s",
			job.ID, args.DocumentID, err, time.Since(start).Round(time.Millisecond))
		return err
	}
	log.Printf("[IngestKnowledgeDocument] job_id=%d document_id=%s ok elapsed=%s",
		job.ID, args.DocumentID, time.Since(start).Round(time.Millisecond))
	return nil
}
