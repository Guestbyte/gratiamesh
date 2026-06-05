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
	uri := strings.TrimSpace(pgText(doc.SourceURI))
	if strings.HasPrefix(uri, "s3:") {
		return loadDocumentBytesFromS3Source(ctx, doc, strings.TrimPrefix(uri, "s3:"))
	}
	if strings.HasPrefix(uri, "drive-datasource:") || strings.HasPrefix(uri, "drive-inline:") {
		return LoadDocumentBytesFromDrive(ctx, doc, driveFileIDFromURI(uri))
	}
	if strings.HasPrefix(uri, "git-datasource:") || strings.HasPrefix(uri, "git-inline:") {
		if doc.StorageKey.Valid && doc.StorageKey.String != "" && storage.Default().Enabled() {
			data, ct, err := storage.Default().Get(ctx, doc.StorageKey.String)
			if err == nil && len(data) > 0 {
				if ct == "" {
					ct = pgText(doc.ContentType)
				}
				return data, ct, nil
			}
		}
		return LoadDocumentBytesFromGit(ctx, doc, gitPathFromURI(uri))
	}
	if strings.HasPrefix(uri, "web:") {
		if doc.StorageKey.Valid && doc.StorageKey.String != "" && storage.Default().Enabled() {
			data, ct, err := storage.Default().Get(ctx, doc.StorageKey.String)
			if err == nil && len(data) > 0 {
				if ct == "" {
					ct = pgText(doc.ContentType)
				}
				return data, ct, nil
			}
		}
		return nil, "", fmt.Errorf("web document has no stored content")
	}
	if strings.HasPrefix(uri, "microsoft365-datasource:") || strings.HasPrefix(uri, "microsoft365-inline:") {
		return LoadDocumentBytesFromMicrosoft365(ctx, doc, microsoft365ItemIDFromURI(uri))
	}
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

func loadDocumentBytesFromS3Source(ctx context.Context, doc db.GratiaKnowledgeDocument, objectKey string) ([]byte, string, error) {
	q := db.New(db.Pool)
	k, err := q.GetKnowledgeByID(ctx, doc.KnowledgeID)
	if err != nil {
		return nil, "", err
	}
	conn, err := ResolveS3Connection(ctx, q, k)
	if err != nil {
		return nil, "", err
	}
	data, ct, err := storage.GetObject(ctx, conn.Store, conn.Bucket, objectKey)
	if err != nil {
		return nil, "", err
	}
	if ct == "" {
		ct = resolveContentType("", doc.FileName, data)
	} else {
		ct = resolveContentType(ct, doc.FileName, data)
	}
	if doc.StorageKey.Valid && doc.StorageKey.String != "" && storage.Default().Enabled() {
		_ = storage.Default().Put(ctx, doc.StorageKey.String, ct, data)
	}
	return data, ct, nil
}

// extractText turns raw document bytes into plaintext. Plain-text and
// markdown short-circuit to a string cast; everything else is shipped
// through the Tika extractor.
func extractText(ctx context.Context, contentType, fileName string, raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", fmt.Errorf("empty file")
	}
	ct := resolveContentType(contentType, fileName, raw)
	if ct == "text/plain" || ct == "text/markdown" ||
		strings.HasSuffix(strings.ToLower(fileName), ".txt") ||
		strings.HasSuffix(strings.ToLower(fileName), ".md") {
		return string(raw), nil
	}
	tika := extraction.NewTikaClient()
	return tika.Extract(ctx, ct, fileName, bytes.NewReader(raw))
}

// resolveContentType prefers magic-byte sniffing over unreliable S3 metadata.
func resolveContentType(declared, fileName string, raw []byte) string {
	if len(raw) >= 4 && bytes.HasPrefix(raw, []byte("%PDF")) {
		return "application/pdf"
	}
	if len(raw) >= 4 && raw[0] == 0x50 && raw[1] == 0x4B && raw[2] == 0x03 && raw[3] == 0x04 {
		switch strings.ToLower(filepath.Ext(fileName)) {
		case ".docx":
			return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		case ".pptx":
			return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
		case ".xlsx":
			return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		}
	}
	ct := strings.ToLower(strings.TrimSpace(declared))
	switch ct {
	case "", "application/octet-stream", "binary/octet-stream", "application/x-download":
		return guessContentType(fileName)
	}
	if strings.HasPrefix(ct, "text/plain") && strings.HasSuffix(strings.ToLower(fileName), ".pdf") {
		return "application/pdf"
	}
	return declared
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
