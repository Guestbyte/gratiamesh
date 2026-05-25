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

	"gratia/internal/db"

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
func IngestDocument(ctx context.Context, q *db.Queries, docID uuid.UUID) error {
	doc, err := q.GetKnowledgeDocumentByID(ctx, docID)
	if err != nil {
		return err
	}
	k, err := q.GetKnowledgeByID(ctx, doc.KnowledgeID)
	if err != nil {
		return err
	}

	_ = q.UpdateKnowledgeDocumentStatus(ctx, db.UpdateKnowledgeDocumentStatusParams{ID: docID, Status: "extracting"})
	_ = q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: k.ID, Status: "extracting"})

	text := strings.TrimSpace(pgText(doc.ExtractedText))
	if text == "" {
		raw, contentType, err := loadDocumentBytes(ctx, doc)
		if err != nil {
			markDocError(ctx, q, docID, k.ID, "load file: "+err.Error())
			return err
		}
		text, err = extractText(ctx, contentType, doc.FileName, raw)
		if err != nil {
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

	if err := ReindexKnowledge(ctx, q, k.ID); err != nil {
		if errors.Is(err, ErrEmbeddingUnavailable) {
			return err
		}
		markDocError(ctx, q, docID, k.ID, err.Error())
		return err
	}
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
