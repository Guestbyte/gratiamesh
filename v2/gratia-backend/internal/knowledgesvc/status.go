package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// RefreshKnowledgeStatus aggregates per-document statuses onto the
// parent knowledge row using these rules:
//   - no documents at all       → "pending"
//   - every document ready      → "ready"
//   - at least one ready        → "ready" (partial success is still useful)
//   - only errors, none ready   → "error"
//   - otherwise (still ingesting)→ "embedding"
//
// The "embedding" name is historical; it covers any non-terminal state
// (extracting, chunking, etc.).
func RefreshKnowledgeStatus(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) error {
	rows, err := q.CountKnowledgeDocumentsByStatus(ctx, knowledgeID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: knowledgeID, Status: "pending"})
	}
	var total, ready, errCount int64
	for _, r := range rows {
		total += r.Count
		switch r.Status {
		case "ready":
			ready = r.Count
		case "error":
			errCount = r.Count
		}
	}
	status := "embedding"
	switch {
	case ready == total:
		status = "ready"
	case errCount > 0 && ready == 0:
		status = "error"
	case ready > 0:
		status = "ready"
	}
	return q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: knowledgeID, Status: status})
}

// markDocError sets the last_error on both the failing document and its
// parent knowledge row. Best-effort; errors are intentionally swallowed
// because the caller is already returning a user-facing error.
func markDocError(ctx context.Context, q *db.Queries, docID, knowledgeID uuid.UUID, msg string) {
	_ = q.UpdateKnowledgeDocumentError(ctx, db.UpdateKnowledgeDocumentErrorParams{
		ID:        docID,
		LastError: pgtype.Text{String: msg, Valid: true},
	})
	_ = q.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
		ID:        knowledgeID,
		LastError: pgtype.Text{String: msg, Valid: true},
	})
}
