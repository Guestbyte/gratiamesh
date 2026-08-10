package knowledgesvc

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"gratia/internal/db"
	"gratia/internal/extraction"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"
	"gratia/internal/storage"

	"github.com/google/uuid"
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

// extractText turns raw document bytes into plaintext. The active backend
// is selected by ResolveMode(q, knowledgeID); short-circuits (text/*,
// JSON, etc.) run without consulting Tika even in tika mode. The registry
// is fetched from DefaultRegistry(); callers may override by passing nil
// and using extractTextWithRegistry for tests.
// jobSkipOCR comes from IngestKnowledgeDocumentJob when sync OCR budget is hit.
func extractText(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, contentType, fileName, sourceURI string, raw []byte, jobSkipOCR bool) (string, error) {
	if len(raw) == 0 {
		return "", fmt.Errorf("empty file")
	}
	mode, err := ResolveMode(ctx, q, knowledgeID)
	if err != nil {
		return "", fmt.Errorf("resolve extraction mode: %w", err)
	}
	if err := EnsureModeAvailable(ctx, mode); err != nil {
		return "", err
	}
	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		return "", fmt.Errorf("get settings for max_bytes: %w", err)
	}
	maxBytes := extraction.ResolveMaxBytes(settings)
	if int64(len(raw)) > maxBytes {
		return "", fmt.Errorf("file exceeds extraction max bytes (%d)", maxBytes)
	}
	ct := resolveContentType(contentType, fileName, raw)
	if isPlainTextLike(ct, fileName) {
		return string(raw), nil
	}
	registry := DefaultRegistry()
	ex, ok := registry.ForContentType(ct, mode)
	if !ok {
		return "", fmt.Errorf("unsupported content type %q for mode %s", ct, mode)
	}
	opts := extraction.ExtractOptions{
		FileName: fileName,
		MaxBytes: maxBytes,
	}
	if mode == extraction.ModeInternal {
		k, kerr := q.GetKnowledgeByID(ctx, knowledgeID)
		if kerr != nil {
			return "", fmt.Errorf("get knowledge for OCR: %w", kerr)
		}
		ocrCfg := extraction.ParseOCRConfigJSON(settings.ExtractionOcrConfig)
		if settings.ExtractionOcrLLMID.Valid {
			ocrCfg.LLMID = settings.ExtractionOcrLLMID.UUID
			if llm, llmErr := q.GetLLMByID(ctx, settings.ExtractionOcrLLMID.UUID); llmErr == nil && llm.Enabled {
				modelName := llmgateway.EffectiveModelName(llm.ModelName, llm.Name)
				ocrCfg.Model = llmgateway.BifrostModelID(llm.Provider, modelName)
			}
		}
		enabled, reason := ResolveOCREnabled(k, settings.ExtractionOcrEnabled, ocrCfg, fileName, sourceURI, jobSkipOCR)
		opts.OCREnabled = enabled
		opts.OCRConfig = ocrCfg
		if opts.OCREnabled && strings.TrimSpace(opts.OCRConfig.Model) == "" {
			opts.OCREnabled = false
			reason = extraction.OCRSkipDisabled
		}
		// Day budget for standalone images (PDF embedded images check per call).
		if opts.OCREnabled && extraction.LooksLikeImageFile(fileName) {
			if !extraction.TryConsumeOCRDayBudget(1, ocrCfg.MaxImagesPerDay) {
				opts.OCREnabled = false
				reason = extraction.OCRSkipDayBudget
			}
		}
		if !opts.OCREnabled && isImageContentType(ct, fileName) {
			metrics.AddOCRImage("skipped")
			body := fmt.Sprintf("### Visible text (OCR)\n(none)\n\n### Description\nOCR skipped (%s).", reason)
			return extraction.FormatImageKnowledgeMarkdown(fileName, ct, body), nil
		}
	}
	res, err := ex.Extract(ctx, bytes.NewReader(raw), opts)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(res.Text)
	if text == "" && len(res.Warnings) > 0 {
		return "", fmt.Errorf("no text extracted (%s)", strings.Join(res.Warnings, "; "))
	}
	return res.Text, nil
}

func isImageContentType(ct, fileName string) bool {
	lc := strings.ToLower(strings.TrimSpace(ct))
	switch {
	case strings.HasPrefix(lc, "image/png"),
		strings.HasPrefix(lc, "image/jpeg"),
		strings.HasPrefix(lc, "image/jpg"),
		strings.HasPrefix(lc, "image/webp"),
		strings.HasPrefix(lc, "image/gif"):
		return true
	}
	return extraction.LooksLikeImageFile(fileName)
}

// isPlainTextLike returns true for content types / extensions that bypass
// any extractor. Both modes share this gate.
func isPlainTextLike(ct, fileName string) bool {
	lcExt := strings.ToLower(filepath.Ext(fileName))
	if strings.HasPrefix(strings.ToLower(ct), "text/") {
		return true
	}
	switch lcExt {
	case ".txt", ".md", ".markdown", ".csv", ".json", ".ndjson", ".yaml", ".yml", ".xml":
		return true
	}
	return false
}

// resolveContentType prefers magic-byte sniffing over unreliable S3 metadata.
func resolveContentType(declared, fileName string, raw []byte) string {
	if len(raw) >= 4 && bytes.HasPrefix(raw, []byte("%PDF")) {
		return "application/pdf"
	}
	if len(raw) >= 8 && bytes.Equal(raw[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return "image/png"
	}
	if len(raw) >= 3 && raw[0] == 0xFF && raw[1] == 0xD8 && raw[2] == 0xFF {
		return "image/jpeg"
	}
	if len(raw) >= 6 && (bytes.HasPrefix(raw, []byte("GIF87a")) || bytes.HasPrefix(raw, []byte("GIF89a"))) {
		return "image/gif"
	}
	if len(raw) >= 12 && bytes.HasPrefix(raw, []byte("RIFF")) && bytes.Equal(raw[8:12], []byte("WEBP")) {
		return "image/webp"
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
	case ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".html", ".htm":
		return "text/html"
	case ".md", ".markdown":
		return "text/markdown"
	case ".json":
		return "application/json"
	case ".csv":
		return "text/csv"
	case ".yaml", ".yml":
		return "application/yaml"
	case ".xml":
		return "text/xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	default:
		return "application/octet-stream"
	}
}
