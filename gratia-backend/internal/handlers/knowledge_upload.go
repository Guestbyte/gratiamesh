package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/extraction"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
	"gratia/internal/slugutil"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type UploadKnowledgeResponse struct {
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	DocumentID  uuid.UUID `json:"document_id"`
	Status      string    `json:"status"`
}

// UploadKnowledge creates a files-type collection (or uses knowledge_id) and ingests one document.
func UploadKnowledge(w http.ResponseWriter, r *http.Request) {
	if !storage.Default().Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage not configured")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	// Resolve the configured ceiling before parsing so MaxBytesReader
	// enforces it at the HTTP layer (cheaper than reading 500 MiB and
	// rejecting after the fact).
	settings, err := queries.GetAppSettings(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "settings unavailable")
		return
	}
	maxBytes := extraction.ResolveMaxBytes(settings)
	// Pad by 1 KiB so multipart overhead and headers don't trip the cap.
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+1024)
	if err := r.ParseMultipartForm(maxBytes + 1024); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "failed to parse form")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "file required")
		return
	}
	defer file.Close()

	name := r.FormValue("name")
	if name == "" {
		name = header.Filename
	}
	description := r.FormValue("description")
	knowledgeIDStr := strings.TrimSpace(r.FormValue("knowledge_id"))

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		ext := strings.ToLower(filepath.Ext(header.Filename))
		switch ext {
		case ".txt":
			contentType = "text/plain"
		case ".pdf":
			contentType = "application/pdf"
		case ".docx":
			contentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		case ".html", ".htm":
			contentType = "text/html"
		case ".md":
			contentType = "text/markdown"
		default:
			contentType = "application/octet-stream"
		}
	}

	raw, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_upload:read", err)
		return
	}
	if int64(len(raw)) > maxBytes {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file exceeds %d bytes", maxBytes))
		return
	}

	var knowledgeID uuid.UUID
	if knowledgeIDStr != "" {
		knowledgeID, err = uuid.Parse(knowledgeIDStr)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge_id")
			return
		}
		k, err := queries.GetKnowledgeByID(ctx, knowledgeID)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if k.SourceType == "s3" {
			httpx.WriteError(w, http.StatusBadRequest, "cannot upload files to s3-backed knowledge; use sync-s3")
			return
		}
		if k.SourceType == "drive" {
			httpx.WriteError(w, http.StatusBadRequest, "cannot upload files to drive-backed knowledge; use sync-drive")
			return
		}
		if k.SourceType == "git" {
			httpx.WriteError(w, http.StatusBadRequest, "cannot upload files to git-backed knowledge; use sync-git")
			return
		}
		if k.SourceType == "web" {
			httpx.WriteError(w, http.StatusBadRequest, "cannot upload files to web-backed knowledge; use sync-web")
			return
		}
	} else {
		k, err := queries.CreateKnowledgeCollection(ctx, db.CreateKnowledgeCollectionParams{
			Name:        name,
			Slug:        slugutil.FromName(name, "knowledge"),
			Description: pgtype.Text{String: description, Valid: description != ""},
			SourceType:  "files",
			S3Prefix:    pgtype.Text{},
			S3Bucket:    pgtype.Text{},
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/knowledge_upload", err)
			return
		}
		knowledgeID = k.ID
	}

	docID := uuid.New()
	objectKey := storage.Key(storage.PrefixKnowledge, knowledgeID.String()+"/"+docID.String(), header.Filename)
	if err := storage.Default().Put(ctx, objectKey, contentType, raw); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "storage upload failed")
		return
	}

	doc, err := queries.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
		KnowledgeID:   knowledgeID,
		FileName:      header.Filename,
		ContentType:   pgtype.Text{String: contentType, Valid: true},
		FileSize:      pgtype.Int8{Int64: int64(len(raw)), Valid: true},
		StorageKey:    pgtype.Text{String: objectKey, Valid: true},
		ExtractedText: pgtype.Text{},
		Status:        "pending",
		SourceURI:     pgtype.Text{},
	})
	if err != nil {
		_ = storage.Default().Delete(ctx, objectKey)
		httpx.WriteInternalError(w, "handlers/knowledge_upload", err)
		return
	}

	if err := knowledgesvc.EnqueueDocumentIngest(ctx, queries, doc.ID); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_upload", fmt.Errorf("enqueue ingest: %w", err))
		return
	}

	k, _ := queries.GetKnowledgeByID(ctx, knowledgeID)
	status := "pending"
	if k.ID != uuid.Nil && k.Status != "" {
		status = k.Status
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"knowledge_id":    knowledgeID,
		"document_id":     doc.ID,
		"status":          status,
		"document_status": "pending",
		"queued":          true,
	})
}

func ReindexKnowledge(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	if err := knowledgesvc.EnqueueKnowledgeReindex(ctx, queries, id, "manual"); err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteInternalError(w, "handlers/knowledge_upload", err)
		return
	}
	name := id.String()
	if k, gerr := queries.GetKnowledgeByID(ctx, id); gerr == nil {
		name = k.Name
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "reindex", ResourceType: "knowledge",
		ResourceID: id.String(), ResourceName: name,
		Summary: "queued ReindexKnowledgeJob via API",
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"knowledge_id": id,
		"queued":       true,
		"job_kind":     "ReindexKnowledgeJob",
	})
}
