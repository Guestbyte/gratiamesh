package knowledgesvc

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"gratia/internal/db"
	"gratia/internal/extraction"
	"gratia/internal/storage"
)

// loadDocumentBytes pulls the original raw bytes for a document from
// object storage. We do NOT fall back to inline DB bytes here: ingest
// only runs on documents that were uploaded through the S3-aware path,
// so a missing storage key is a programming error, not user input.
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

// extractText turns raw document bytes into plaintext. Plain-text and
// markdown short-circuit to a string cast; everything else is shipped
// through the Tika extractor. The content type guess from the filename
// is only used when the upload didn't carry one.
func extractText(ctx context.Context, contentType, fileName string, raw []byte) (string, error) {
	ct := strings.TrimSpace(contentType)
	if ct == "" {
		ct = guessContentType(fileName)
	}
	if ct == "text/plain" || ct == "text/markdown" ||
		strings.HasSuffix(strings.ToLower(fileName), ".txt") ||
		strings.HasSuffix(strings.ToLower(fileName), ".md") {
		return string(raw), nil
	}
	tika := extraction.NewTikaClient()
	return tika.Extract(ctx, ct, bytes.NewReader(raw))
}

// guessContentType maps a filename extension to a MIME type. The
// fallback is application/octet-stream so the Tika client picks its own
// magic-number detection rather than the wrong text branch.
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
