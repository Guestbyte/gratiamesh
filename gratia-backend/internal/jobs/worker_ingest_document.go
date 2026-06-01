package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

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
	if err := knowledgesvc.IngestDocument(ctx, w.Queries, args.DocumentID); err != nil {
		log.Printf("[IngestKnowledgeDocument] document_id=%s err=%v", args.DocumentID, err)
		return err
	}
	return nil
}
