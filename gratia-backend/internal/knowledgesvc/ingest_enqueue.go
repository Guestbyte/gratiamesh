package knowledgesvc

import (
	"context"
	"time"

	"gratia/internal/db"
	"gratia/internal/extraction"

	"github.com/google/uuid"
)

// IngestDocumentJobArgs is stored on IngestKnowledgeDocumentJob.
type IngestDocumentJobArgs struct {
	DocumentID uuid.UUID `json:"document_id"`
	// SkipOCR forces OCR off for this job (sync per-run image budget exhausted).
	SkipOCR bool `json:"skip_ocr,omitempty"`
}

// EnqueueDocumentIngest schedules extraction + reindex for one document on the
// background worker (IngestKnowledgeDocumentJob). Callers that accept uploads
// MUST use this instead of IngestDocument so the API stays non-blocking.
func EnqueueDocumentIngest(ctx context.Context, q *db.Queries, docID uuid.UUID) error {
	return EnqueueDocumentIngestOpts(ctx, q, IngestDocumentJobArgs{DocumentID: docID})
}

// EnqueueDocumentIngestOpts enqueues ingest with optional SkipOCR.
func EnqueueDocumentIngestOpts(ctx context.Context, q *db.Queries, args IngestDocumentJobArgs) error {
	return enqueueBackgroundJob(ctx, q, jobKindIngestKnowledgeDocument, args, ingestJobMaxAttempts, time.Time{})
}

func loadOCRConfigForSync(ctx context.Context, q *db.Queries) extraction.OCRConfig {
	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		return extraction.DefaultOCRConfig(extraction.OCRConfig{})
	}
	return extraction.ParseOCRConfigJSON(settings.ExtractionOcrConfig)
}

// decideSyncSkipOCR updates the sync OCR counter and returns whether this
// image should skip vision OCR for the remainder of the sync.
func decideSyncSkipOCR(fileName string, counter *extraction.SyncOCRCounter, cfg extraction.OCRConfig) bool {
	if extraction.ShouldSkipOCRForSyncKey(fileName, counter, cfg) {
		return true
	}
	extraction.NoteSyncOCRImage(fileName, counter)
	return false
}
