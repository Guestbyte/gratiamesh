// Package knowledgesvc owns the document → chunks → embeddings pipeline
// that backs the Knowledge feature. The package is split by verb:
//
//   - ingest.go:   IngestDocument — entry point for a freshly uploaded doc.
//   - reindex.go:  ReindexKnowledge + chunk/embedding helpers.
//   - status.go:   RefreshKnowledgeStatus + markDocError.
//   - extract.go:  text extraction + content-type guessing.
//   - document_io.go: storage IO (preview, download bytes).
//   - s3sync.go:   periodic S3 source-of-truth sync.
//
// Public functions are the verbs the rest of the system can call;
// everything else (chunking, embedding) stays package-private.
package knowledgesvc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/metrics"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ErrEmbeddingUnavailable means the document was chunked and persisted but
// the Bifrost-backed embedder is unreachable. Callers should surface this
// as a partial success (chunks are queryable via trigram fallback).
var ErrEmbeddingUnavailable = errors.New("embeddings unavailable")

// IngestDocument extracts text if needed, persists it, then triggers a
// full reindex of the parent collection. Reindexing the collection (vs.
// only the new doc) keeps chunk ordinals consistent on retries — the
// chunks table has a UNIQUE (knowledge_id, ord) constraint that would
// otherwise blow up on duplicate ords.

// IngestOptions controls optional ingest behavior for a single document job.
type IngestOptions struct {
	SkipOCR bool
}

func IngestDocument(ctx context.Context, q *db.Queries, docID uuid.UUID) error {
	return IngestDocumentWithOpts(ctx, q, docID, IngestOptions{})
}

// IngestDocumentWithOpts is IngestDocument with job-level OCR skip (sync budgets).
func IngestDocumentWithOpts(ctx context.Context, q *db.Queries, docID uuid.UUID, opts IngestOptions) error {
	doc, err := q.GetKnowledgeDocumentByID(ctx, docID)
	if err != nil {
		// Document was removed (e.g. S3 tombstone) while a job was still queued.
		return nil
	}
	k, err := q.GetKnowledgeByID(ctx, doc.KnowledgeID)
	if err != nil {
		return err
	}

	_ = q.UpdateKnowledgeDocumentStatus(ctx, db.UpdateKnowledgeDocumentStatusParams{ID: docID, Status: "extracting"})
	owner := pgText(k.IndexLockOwner)
	if !(IsKnowledgeIndexActive(k) && (owner == IndexOwnerS3Sync || owner == IndexOwnerDriveSync || owner == IndexOwnerGitSync || owner == IndexOwnerWebSync || owner == IndexOwnerMicrosoft365Sync || owner == IndexOwnerAzureBlobSync || owner == IndexOwnerSFTPSync)) {
		_ = q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: k.ID, Status: "extracting"})
	}

	text := strings.TrimSpace(pgText(doc.ExtractedText))
	if text == "" {
		raw, contentType, err := loadDocumentBytes(ctx, doc)
		if err != nil {
			markDocError(ctx, q, docID, k.ID, "load file: "+err.Error())
			return err
		}
		text, err = extractText(ctx, q, doc.KnowledgeID, contentType, doc.FileName, pgText(doc.SourceURI), raw, opts.SkipOCR)
		if err != nil {
			if errors.Is(err, ErrDocumentSkipped) {
				reason := strings.TrimPrefix(err.Error(), ErrDocumentSkipped.Error()+": ")
				markDocSkipped(ctx, q, docID, k.ID, reason)
				return nil
			}
			markDocError(ctx, q, docID, k.ID, "extraction: "+err.Error())
			return err
		}
		_, _ = q.UpdateKnowledgeDocument(ctx, db.UpdateKnowledgeDocumentParams{
			ID:            docID,
			FileName:      doc.FileName,
			ContentType:   doc.ContentType,
			FileSize:      doc.FileSize,
			StorageKey:    doc.StorageKey,
			ExtractedText: pgtype.Text{String: text, Valid: true},
			Status:        "extracting",
			LastError:     pgtype.Text{},
		})
	}

	if strings.TrimSpace(text) == "" {
		markDocError(ctx, q, docID, k.ID, "no text extracted")
		return fmt.Errorf("no text extracted")
	}

	// During S3/Drive batch sync, defer collection reindex until finalize phase.
	if isS3BatchIngest(ctx, q, k) || isDriveBatchIngest(ctx, q, k) || isGitBatchIngest(ctx, q, k) || isWebBatchIngest(ctx, q, k) || isMicrosoft365BatchIngest(ctx, q, k) {
		_ = q.UpdateKnowledgeDocumentStatus(ctx, db.UpdateKnowledgeDocumentStatusParams{ID: docID, Status: "ready"})
		_ = RefreshKnowledgeStatus(ctx, q, k.ID)
		metrics.IncIngestDocument("ok")
		return nil
	}

	ok, err := BeginIndexRun(ctx, q, k.ID, IndexOwnerIngest, IndexTriggerIngest)
	if err != nil {
		return err
	}
	if !ok {
		RecordIndexRunSkipped(ctx, q, k.ID, IndexTriggerIngest, ErrIndexInProgress.Error())
		return finishIngestDeferredReindex(ctx, q, docID, k.ID)
	}
	start := time.Now()
	if _, err := reindexKnowledgeUnlocked(ctx, q, k.ID); err != nil {
		finish := IndexRunFinish{Status: IndexRunStatusFailed, Error: err.Error()}
		if errors.Is(err, ErrEmbeddingUnavailable) {
			finish.Status = IndexRunStatusCompleted
			finish.Details = map[string]any{"embedding_warning": err.Error()}
		}
		if errors.Is(err, ErrIndexInProgress) {
			// Row lock held but advisory reindex lock busy (another worker / stale
			// session lock). Release row lock, keep extracted text, defer reindex.
			finish.Status = IndexRunStatusSkippedOverlap
			finish.Error = ErrIndexInProgress.Error()
			_ = EndIndexRun(ctx, q, k.ID, IndexOwnerIngest, time.Since(start), finish)
			return finishIngestDeferredReindex(ctx, q, docID, k.ID)
		}
		_ = EndIndexRun(ctx, q, k.ID, IndexOwnerIngest, time.Since(start), finish)
		if errors.Is(err, ErrEmbeddingUnavailable) {
			_ = q.UpdateKnowledgeDocumentStatus(ctx, db.UpdateKnowledgeDocumentStatusParams{ID: docID, Status: "ready"})
			_ = RefreshKnowledgeStatus(ctx, q, k.ID)
			metrics.IncIngestDocument("ok")
			// Soft success: do not retry the ingest job (would re-fan-out work).
			return nil
		}
		markDocError(ctx, q, docID, k.ID, err.Error())
		return err
	}
	_ = EndIndexRun(ctx, q, k.ID, IndexOwnerIngest, time.Since(start), IndexRunFinish{
		Status:  IndexRunStatusCompleted,
		Details: map[string]any{"document_id": docID.String()},
	})
	_ = q.UpdateKnowledgeDocumentStatus(ctx, db.UpdateKnowledgeDocumentStatusParams{ID: docID, Status: "ready"})
	_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	metrics.IncIngestDocument("ok")
	return nil
}

// finishIngestDeferredReindex marks the document ready after a successful
// extract when collection reindex could not run now (overlap). Schedules a
// follow-up ReindexKnowledgeJob instead of failing the document.
func finishIngestDeferredReindex(ctx context.Context, q *db.Queries, docID, knowledgeID uuid.UUID) error {
	_ = q.ClearKnowledgeDocumentLastError(ctx, db.ClearKnowledgeDocumentLastErrorParams{
		ID:     docID,
		Status: "ready",
	})
	if err := EnsureKnowledgeReindexQueued(ctx, q, knowledgeID, "ingest_deferred"); err != nil {
		return fmt.Errorf("defer reindex after overlap: %w", err)
	}
	_ = RefreshKnowledgeStatus(ctx, q, knowledgeID)
	metrics.IncIngestDocument("ok")
	return nil
}

// pgText is the package-wide helper to read a pgtype.Text as a plain
// string (treating NULL as ""). Lives in ingest.go because it is the
// entry-point file every other knowledgesvc file pulls into the build.
func pgText(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}
