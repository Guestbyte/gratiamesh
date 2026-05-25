package knowledgesvc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/extraction"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	chunkSize    = 800
	chunkOverlap = 100
)

// ErrEmbeddingUnavailable means text was chunked but Bifrost embeddings failed.
var ErrEmbeddingUnavailable = errors.New("embeddings unavailable")

// IngestDocument extracts text (if needed), chunks into the parent knowledge, and embeds vectors.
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

	// Rebuild chunks/embeddings for the whole collection (avoids duplicate ords on retry).
	if err := ReindexKnowledge(ctx, q, k.ID); err != nil {
		if errors.Is(err, ErrEmbeddingUnavailable) {
			return err
		}
		markDocError(ctx, q, docID, k.ID, err.Error())
		return err
	}
	return nil
}

// ReindexKnowledge rebuilds all chunks from every document in the collection.
func ReindexKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) error {
	if err := q.DeleteChunksByKnowledgeID(ctx, knowledgeID); err != nil {
		return err
	}
	if err := q.DeleteEmbeddingsByKnowledgeID(ctx, knowledgeID); err != nil {
		return err
	}

	docs, err := q.ListKnowledgeDocuments(ctx, knowledgeID)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		text := strings.TrimSpace(pgText(doc.ExtractedText))
		if text == "" {
			continue
		}
		if err := appendDocumentChunks(ctx, q, knowledgeID, doc.ID, text); err != nil {
			return err
		}
		_ = q.UpdateKnowledgeDocumentStatus(ctx, db.UpdateKnowledgeDocumentStatusParams{ID: doc.ID, Status: "ready"})
	}
	if err := embedKnowledge(ctx, q, knowledgeID); err != nil {
		_ = RefreshKnowledgeStatus(ctx, q, knowledgeID)
		return err
	}
	return RefreshKnowledgeStatus(ctx, q, knowledgeID)
}

func appendDocumentChunks(ctx context.Context, q *db.Queries, knowledgeID, docID uuid.UUID, text string) error {
	parts := extraction.Chunk(text, chunkSize, chunkOverlap)
	if len(parts) == 0 {
		return nil
	}
	existing, err := q.ListChunksByKnowledgeID(ctx, knowledgeID)
	if err != nil {
		return err
	}
	startOrd := int32(len(existing))
	for i, part := range parts {
		_, err := q.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: knowledgeID,
			Ord:         startOrd + int32(i),
			Content:     part,
			CharCount:   int32(len(part)),
		})
		if err != nil {
			return err
		}
	}
	_ = docID
	return nil
}

func embedKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) error {
	if db.Pool == nil {
		return nil
	}
	spec, err := embedding.ResolveForKnowledgeID(ctx, q, knowledgeID)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrEmbeddingUnavailable, err)
	}
	emb := embedding.NewEmbedderFromGateway(spec.BifrostModel)
	if emb == nil {
		return fmt.Errorf("%w: embedder not configured", ErrEmbeddingUnavailable)
	}
	vec := vectorrepo.NewVectorRepo(db.Pool)
	if err := embedding.IndexKnowledgeChunks(ctx, q, vec, emb, knowledgeID, spec.StorageKey); err != nil {
		log.Printf("[knowledgesvc] embedding failed knowledge=%s model=%s: %v", knowledgeID, spec.BifrostModel, err)
		return fmt.Errorf("%w: %w", ErrEmbeddingUnavailable, err)
	}
	return nil
}

func loadDocumentBytes(ctx context.Context, doc db.GratiaKnowledgeDocument) ([]byte, string, error) {
	if doc.StorageKey.Valid && doc.StorageKey.String != "" && storage.Default().Enabled() {
		data, ct, err := storage.Default().Get(ctx, doc.StorageKey.String)
		if err != nil {
			return nil, "", err
		}
		if ct == "" {
			ct = pgText(doc.ContentType)
		}
		return data, ct, nil
	}
	return nil, "", fmt.Errorf("document has no storage key")
}

func extractText(ctx context.Context, contentType, fileName string, raw []byte) (string, error) {
	ct := strings.TrimSpace(contentType)
	if ct == "" {
		ct = guessContentType(fileName)
	}
	if ct == "text/plain" || ct == "text/markdown" || strings.HasSuffix(strings.ToLower(fileName), ".txt") || strings.HasSuffix(strings.ToLower(fileName), ".md") {
		return string(raw), nil
	}
	tika := extraction.NewTikaClient()
	return tika.Extract(ctx, ct, bytes.NewReader(raw))
}

func guessContentType(fileName string) string {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".pdf":
		return "application/pdf"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".html", ".htm":
		return "text/html"
	case ".md":
		return "text/markdown"
	default:
		return "application/octet-stream"
	}
}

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

// RefreshKnowledgeStatus aggregates document statuses onto the knowledge row.
func RefreshKnowledgeStatus(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) error {
	rows, err := q.CountKnowledgeDocumentsByStatus(ctx, knowledgeID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: knowledgeID, Status: "pending"})
	}
	var total int64
	ready := int64(0)
	errCount := int64(0)
	for _, r := range rows {
		total += r.Count
		if r.Status == "ready" {
			ready = r.Count
		}
		if r.Status == "error" {
			errCount = r.Count
		}
	}
	status := "embedding"
	if ready == total {
		status = "ready"
	} else if errCount > 0 && ready == 0 {
		status = "error"
	} else if ready > 0 {
		status = "ready"
	}
	return q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: knowledgeID, Status: status})
}

func pgText(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}
