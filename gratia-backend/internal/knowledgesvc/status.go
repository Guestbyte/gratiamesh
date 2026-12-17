package knowledgesvc

import (
	"context"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/metrics"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ErrDegradedNoEmbeddings is stored on the knowledge row when chunks exist
// but vector embeddings were not persisted (RAG search will miss most queries).
const ErrDegradedNoEmbeddings = "chunks indexed but embeddings missing; reindex the collection"

// RefreshKnowledgeStatus aggregates per-document statuses onto the
// parent knowledge row using these rules:
//   - no documents at all       → "pending"
//   - every document ready/skipped → "ready" (or "degraded" if chunks lack embeddings)
//   - at least one ready        → "ready" / "degraded"
//   - only errors, none ready   → "error"
//   - otherwise (still ingesting)→ "embedding"
func RefreshKnowledgeStatus(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) error {
	prevRow, _ := q.GetKnowledgeByID(ctx, knowledgeID)
	prevStatus := prevRow.Status

	rows, err := q.CountKnowledgeDocumentsByStatus(ctx, knowledgeID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: knowledgeID, Status: "pending"})
	}
	var total, ready, errCount, skipped int64
	for _, r := range rows {
		total += r.Count
		switch r.Status {
		case "ready":
			ready = r.Count
		case "error":
			errCount = r.Count
		case "skipped":
			skipped = r.Count
		}
	}
	status := EffectiveKnowledgeStatus(total, ready, errCount, skipped)
	status, degraded := ApplyEmbeddingCoverageStatus(ctx, q, knowledgeID, status)
	if degraded {
		_ = q.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
			ID:        knowledgeID,
			LastError: pgtype.Text{String: ErrDegradedNoEmbeddings, Valid: true},
		})
	} else if status == "ready" {
		_ = q.ClearKnowledgeLastError(ctx, knowledgeID)
	}
	if err := q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: knowledgeID, Status: status}); err != nil {
		return err
	}
	if ShouldEnqueueDiscoverAfterStatus(status, prevStatus) {
		MaybeEnqueueDiscoverKnowledge(ctx, q, knowledgeID, "status_ready")
	}
	if status == "degraded" && prevStatus != "degraded" {
		alerts.MaybeKnowledgeDegradedAlert(ctx, q, knowledgeID, status)
	}
	if status == "error" && prevStatus != "error" {
		alerts.MaybeKnowledgeErrorAlert(ctx, q, knowledgeID, status)
	}
	return nil
}

// EffectiveKnowledgeStatus derives collection status from document counts.
// skipped (MIME omit) does not block ready.
func EffectiveKnowledgeStatus(total, ready, errCount, skipped int64) string {
	if total == 0 {
		return "pending"
	}
	ok := ready + skipped
	switch {
	case ok == total:
		return "ready"
	case errCount > 0 && ready == 0:
		return "error"
	case ready > 0:
		return "ready"
	default:
		return "embedding"
	}
}

// ShouldEnqueueDiscoverAfterStatus is true only on transition into ready.
// Degraded (chunks without embeddings) must not start DI / Discover.
func ShouldEnqueueDiscoverAfterStatus(status, prevStatus string) bool {
	return status == "ready" && prevStatus != status
}

// ApplyEmbeddingCoverageStatus downgrades "ready" to "degraded" when chunks
// exist but embedding coverage is incomplete (embCount < chunkCount).
func ApplyEmbeddingCoverageStatus(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, status string) (string, bool) {
	if status != "ready" {
		return status, false
	}
	chunkCount, err := q.CountKnowledgeChunks(ctx, knowledgeID)
	if err != nil || chunkCount == 0 {
		return status, false
	}
	embCount, err := q.CountKnowledgeEmbeddings(ctx, knowledgeID)
	if err != nil || embCount >= chunkCount {
		return status, false
	}
	return "degraded", true
}

// markDocError sets the last_error on both the failing document and its
// parent knowledge row. Best-effort; errors are intentionally swallowed
// because the caller is already returning a user-facing error.
func markDocError(ctx context.Context, q *db.Queries, docID, knowledgeID uuid.UUID, msg string) {
	metrics.IncIngestDocument("error")
	_ = q.UpdateKnowledgeDocumentError(ctx, db.UpdateKnowledgeDocumentErrorParams{
		ID:        docID,
		LastError: pgtype.Text{String: msg, Valid: true},
	})
	_ = q.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
		ID:        knowledgeID,
		LastError: pgtype.Text{String: msg, Valid: true},
	})
}

// markDocSkipped sets status=skipped with a stable reason code in last_error.
func markDocSkipped(ctx context.Context, q *db.Queries, docID, knowledgeID uuid.UUID, reason string) {
	metrics.IncIngestDocument("skipped")
	msg := reason
	if msg == "" {
		msg = "skipped"
	}
	doc, err := q.GetKnowledgeDocumentByID(ctx, docID)
	if err != nil {
		return
	}
	_, _ = q.UpdateKnowledgeDocument(ctx, db.UpdateKnowledgeDocumentParams{
		ID:            docID,
		FileName:      doc.FileName,
		ContentType:   doc.ContentType,
		FileSize:      doc.FileSize,
		StorageKey:    doc.StorageKey,
		ExtractedText: doc.ExtractedText,
		Status:        "skipped",
		LastError:     pgtype.Text{String: msg, Valid: true},
	})
	_ = RefreshKnowledgeStatus(ctx, q, knowledgeID)
}
