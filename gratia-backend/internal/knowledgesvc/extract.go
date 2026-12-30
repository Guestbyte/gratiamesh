package knowledgesvc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/extraction"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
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
	if strings.HasPrefix(uri, "azure_blob:") {
		return LoadDocumentBytesFromAzureBlob(ctx, doc, strings.TrimPrefix(uri, "azure_blob:"))
	}
	if strings.HasPrefix(uri, "sftp:") {
		return LoadDocumentBytesFromSFTP(ctx, doc, strings.TrimPrefix(uri, "sftp:"))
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

// extractText turns raw document bytes into plaintext.
// When mode=auto, routes per MIME (internal vs tika) with skip when Tika is off.
func extractText(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, contentType, fileName, sourceURI string, raw []byte, jobSkipOCR bool) (string, error) {
	if len(raw) == 0 {
		return "", fmt.Errorf("empty file")
	}
	configured, err := ResolveMode(ctx, q, knowledgeID)
	if err != nil {
		return "", fmt.Errorf("resolve extraction mode: %w", err)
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
	routed := configured
	tikaState := TikaOK

	if configured == extraction.ModeAuto {
		tikaState = ProbeTikaState(ctx)
		dec := DecideAutoRoute(ct, fileName, registry, tikaState)
		if dec.TikaDown {
			_ = q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: knowledgeID, Status: "degraded"})
			_ = q.UpdateKnowledgeError(ctx, db.UpdateKnowledgeErrorParams{
				ID:        knowledgeID,
				LastError: pgtype.Text{String: "tika_down: extraction paused until Tika recovers", Valid: true},
			})
			alerts.MaybeKnowledgeTikaDown(ctx, q, knowledgeID, "tika down (auto)")
			return "", fmt.Errorf("%w: tika down (auto)", ErrModeUnavailable)
		}
		if dec.SkipReason != "" {
			slog.Info("[extraction] skipped", "knowledge", knowledgeID, "file", fileName, "mode", "auto", "routed", "skipped", "reason", dec.SkipReason)
			return "", fmt.Errorf("%w: %s", ErrDocumentSkipped, dec.SkipReason)
		}
		routed = dec.Routed
	} else if err := EnsureModeAvailable(ctx, configured); err != nil {
		if errors.Is(err, ErrModeUnavailable) && configured == extraction.ModeTika {
			alerts.MaybeKnowledgeTikaDown(ctx, q, knowledgeID, err.Error())
		}
		return "", err
	}

	ex, ok := registry.ForContentType(ct, routed)
	if !ok {
		return "", fmt.Errorf("unsupported content type %q for mode %s", ct, routed)
	}
	opts := extraction.ExtractOptions{
		FileName: fileName,
		MaxBytes: maxBytes,
	}
	if routed == extraction.ModeInternal {
		k, kerr := q.GetKnowledgeByID(ctx, knowledgeID)
		if kerr != nil {
			return "", fmt.Errorf("get knowledge for OCR: %w", kerr)
		}
		ocrCfg := extraction.ParseOCRConfigJSON(settings.ExtractionOcrConfig)
		if settings.ExtractionOcrLLMID.Valid {
			ocrCfg.LLMID = settings.ExtractionOcrLLMID.UUID
			if llm, llmErr := q.GetLLMByID(ctx, settings.ExtractionOcrLLMID.UUID); llmErr == nil && llm.Enabled {
				if llmgateway.IsPoolLLM(llm) {
					poolLLM := llm
					ocrCfg.Model = poolLLM.Name
					ocrCfg.CallChat = func(callCtx context.Context, req llmgateway.ChatRequest) ([]byte, error) {
						raw, cand, trace, perr := llmgateway.ExecutePoolChatRequest(callCtx, q, poolLLM, req, llmgateway.PoolRequestRequirements{
							RequireCapabilities: []string{"vision"},
						})
						if perr == nil && cand.LLM.ID != uuid.Nil {
							pIn, pOut := llmgateway.ParseUsageFromBody(raw)
							_ = llmgateway.RecordIngestionPoolUsage(callCtx, q, k.OwnerUserID, db.InsertUsageLogParams{
								LLMID:     uuid.NullUUID{UUID: cand.LLM.ID, Valid: true},
								Model:     poolLLM.Name,
								TokensIn:  pIn,
								TokensOut: pOut,
								Metadata:  llmgateway.MergePoolTraceIntoMetadata([]byte(`{"source":"ocr"}`), &trace),
							})
						}
						return raw, perr
					}
				} else {
					modelName := llmgateway.EffectiveModelName(llm.ModelName, llm.Name)
					if mid, midErr := llmgateway.UpstreamChatModelID(ctx, q, llm); midErr == nil && mid != "" {
						ocrCfg.Model = mid
					} else {
						ocrCfg.Model = llmgateway.BifrostModelID(llm.Provider, modelName)
					}
				}
			}
		}
		enabled, reason := ResolveOCREnabled(k, settings.ExtractionOcrEnabled, ocrCfg, fileName, sourceURI, jobSkipOCR)
		opts.OCREnabled = enabled
		opts.OCRConfig = ocrCfg
		if opts.OCREnabled && ocrCfg.Mode == extraction.OCRModeVisionOnly && strings.TrimSpace(opts.OCRConfig.Model) == "" {
			opts.OCREnabled = false
			reason = extraction.OCRSkipDisabled
		}
		if opts.OCREnabled && ocrCfg.Mode == extraction.OCRModeVisionOnly && extraction.LooksLikeImageFile(fileName) {
			if !extraction.TryConsumeOCRDayBudget(1, ocrCfg.MaxImagesPerDay) {
				opts.OCREnabled = false
				reason = extraction.OCRSkipDayBudget
			}
		}
		if !opts.OCREnabled && isImageContentType(ct, fileName) {
			if configured == extraction.ModeAuto {
				slog.Info("[extraction] skipped", "knowledge", knowledgeID, "file", fileName, "mode", "auto", "reason", extraction.SkipReasonOCRRequiredButDisabled)
				return "", fmt.Errorf("%w: %s", ErrDocumentSkipped, extraction.SkipReasonOCRRequiredButDisabled)
			}
			metrics.AddOCRImage("skipped")
			body := fmt.Sprintf("### Visible text (OCR)\n(none)\n\n### Description\nOCR skipped (%s).", reason)
			return extraction.FormatImageKnowledgeMarkdown(fileName, ct, body), nil
		}
	}

	slog.Info("[extraction]", "knowledge", knowledgeID, "file", fileName, "mode", configured, "routed", routed, "extractor", ex.Name())
	res, err := ex.Extract(ctx, bytes.NewReader(raw), opts)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(res.Text)
	if text == "" && len(res.Warnings) > 0 {
		return "", fmt.Errorf("no text extracted (%s)", strings.Join(res.Warnings, "; "))
	}

	// D22 cascade: auto + PDF via internal with poor text → try Tika if OK.
	if configured == extraction.ModeAuto && routed == extraction.ModeInternal &&
		strings.EqualFold(ct, "application/pdf") &&
		len(extraction.CleanText(text)) < extraction.MinPDFUsefulChars() {
		if tikaState == TikaOK || ProbeTikaState(ctx) == TikaOK {
			if tex, ok := registry.ForContentType(ct, extraction.ModeTika); ok {
				slog.Info("[extraction] pdf cascade to tika", "knowledge", knowledgeID, "file", fileName)
				tres, terr := tex.Extract(ctx, bytes.NewReader(raw), extraction.ExtractOptions{FileName: fileName, MaxBytes: maxBytes})
				if terr == nil && strings.TrimSpace(tres.Text) != "" {
					return tres.Text, nil
				}
			}
		}
		if !opts.OCREnabled || len(extraction.CleanText(text)) < extraction.MinPDFUsefulChars() {
			if ProbeTikaState(ctx) != TikaOK {
				return "", fmt.Errorf("%w: %s", ErrDocumentSkipped, extraction.SkipReasonOCRRequiredScannedPDF)
			}
		}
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
