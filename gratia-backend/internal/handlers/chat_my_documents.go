package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
	"gratia/internal/slugutil"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxMyDocBytes = 25 << 20 // 25 MiB (igual que adjuntos de chat)

type myDocumentResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	FileSize    int64     `json:"file_size"`
	ContentType string    `json:"content_type"`
	CreatedAt   string    `json:"created_at"`
	PreviewURL  string    `json:"preview_url"`
	DownloadURL string    `json:"download_url"`
}

func formatTimestamp(t pgtype.Timestamptz) string {
	if !t.Valid {
		return ""
	}
	return t.Time.UTC().Format("2006-01-02T15:04:05Z")
}

// UploadMyKnowledge stores a user-owned document: creates a files-type
// knowledge collection with owner_user_id set, uploads to userdocs/, and
// enqueues async ingest (Tika + chunking + embedding).
func UploadMyKnowledge(w http.ResponseWriter, r *http.Request) {
	if !storage.Default().Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage not configured")
		return
	}
	userIDStr, err := auth.CurrentUserID(r.Context())
	if err != nil || userIDStr == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil || userID == uuid.Nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid user")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	r.Body = http.MaxBytesReader(w, r.Body, maxMyDocBytes+1024)
	if err := r.ParseMultipartForm(maxMyDocBytes + 1024); err != nil {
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

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = contentTypeByExt(header.Filename)
	}

	raw, err := io.ReadAll(io.LimitReader(file, maxMyDocBytes+1))
	if err != nil {
		httpx.WriteInternalError(w, "handlers/my_documents:read", err)
		return
	}
	if int64(len(raw)) > maxMyDocBytes {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file exceeds %d bytes", maxMyDocBytes))
		return
	}

	embeddingLLMID, err := embedding.DefaultLLMID(ctx, queries)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/my_documents:embedding", err)
		return
	}
	k, err := queries.CreateKnowledgeForOwner(ctx, db.CreateKnowledgeForOwnerParams{
		EmbeddingLLMID: embeddingLLMID,
		Name:           name,
		Slug:           slugutil.FromName(name, "knowledge"),
		Description:    pgtype.Text{String: description, Valid: description != ""},
		ContentType:    pgtype.Text{String: contentType, Valid: true},
		FileName:       pgtype.Text{String: header.Filename, Valid: true},
		FileSize:       pgtype.Int8{Int64: int64(len(raw)), Valid: true},
		SourceType:     "files",
		S3Prefix:       pgtype.Text{},
		S3Bucket:       pgtype.Text{},
		OwnerUserID:    uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/my_documents:create", err)
		return
	}

	if _, err := db.Pool.Exec(ctx, "INSERT INTO gratia.knowledge_personal (knowledge_id) VALUES ($1) ON CONFLICT DO NOTHING", k.ID); err != nil {
		_, _ = queries.DeleteKnowledgeByOwner(ctx, db.DeleteKnowledgeByOwnerParams{ID: k.ID, OwnerUserID: uuid.NullUUID{UUID: userID, Valid: true}})
		httpx.WriteInternalError(w, "handlers/my_documents:personal", err)
		return
	}

	objectKey := storage.Key(storage.PrefixUserDocs, userID.String()+"/"+k.ID.String(), header.Filename)
	if err := storage.Default().Put(ctx, objectKey, contentType, raw); err != nil {
		_, _ = queries.DeleteKnowledgeByOwner(ctx, db.DeleteKnowledgeByOwnerParams{
			ID:          k.ID,
			OwnerUserID: uuid.NullUUID{UUID: userID, Valid: true},
		})
		httpx.WriteError(w, http.StatusInternalServerError, "storage upload failed")
		return
	}

	doc, err := queries.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
		KnowledgeID:   k.ID,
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
		_, _ = queries.DeleteKnowledgeByOwner(ctx, db.DeleteKnowledgeByOwnerParams{
			ID:          k.ID,
			OwnerUserID: uuid.NullUUID{UUID: userID, Valid: true},
		})
		httpx.WriteInternalError(w, "handlers/my_documents:doc", err)
		return
	}

	if err := knowledgesvc.EnqueueDocumentIngest(ctx, queries, doc.ID); err != nil {
		httpx.WriteInternalError(w, "handlers/my_documents:enqueue", fmt.Errorf("enqueue ingest: %w", err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"knowledge_id":    k.ID,
		"document_id":     doc.ID,
		"status":          "pending",
		"document_status": "pending",
		"queued":          true,
	})
}

// ListMyKnowledge returns the authenticated user's personal documents.
func ListMyKnowledge(w http.ResponseWriter, r *http.Request) {
	userIDStr, err := auth.CurrentUserID(r.Context())
	if err != nil || userIDStr == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil || userID == uuid.Nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid user")
		return
	}

	limit, offset := 100, 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, aerr := strconv.Atoi(v); aerr == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, aerr := strconv.Atoi(v); aerr == nil && n >= 0 {
			offset = n
		}
	}

	queries := db.New(db.Pool)
	if err := knowledgesvc.BackfillMyDocumentsEmbeddings(r.Context(), uuid.NullUUID{UUID: userID, Valid: true}); err != nil {
		log.Printf("[handlers/my_documents] embedding backfill: %v", err)
	}
	rows, err := queries.ListKnowledgeByOwner(r.Context(), db.ListKnowledgeByOwnerParams{
		OwnerUserID: uuid.NullUUID{UUID: userID, Valid: true},
		Limit:       int32(limit),
		Offset:      int32(offset),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/my_documents:list", err)
		return
	}

	docs := make([]myDocumentResponse, 0, len(rows))
	for _, k := range rows {
		docs = append(docs, myDocumentResponse{
			ID:          k.ID,
			Name:        k.Name,
			Status:      k.Status,
			FileSize:    k.FileSize.Int64,
			ContentType: k.ContentType.String,
			CreatedAt:   formatTimestamp(k.CreatedAt),
			PreviewURL:  "/api/v1/chat/my-documents/" + k.ID.String() + "/file",
			DownloadURL: "/api/v1/chat/my-documents/" + k.ID.String() + "/file?download=1",
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"documents": docs})
}

// GetMyKnowledgeFile streams a personal document from object storage.
// ?download=1 forces a download (Content-Disposition: attachment); by
// default the response is inline so browsers preview images/PDF in place.
func GetMyKnowledgeFile(w http.ResponseWriter, r *http.Request) {
	userIDStr, err := auth.CurrentUserID(r.Context())
	if err != nil || userIDStr == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil || userID == uuid.Nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid user")
		return
	}
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	queries := db.New(db.Pool)
	k, err := queries.GetKnowledgeByOwner(r.Context(), db.GetKnowledgeByOwnerParams{
		ID:          docID,
		OwnerUserID: uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ctx := r.Context()
	var storageKey string
	docs, err := queries.ListKnowledgeDocuments(ctx, k.ID)
	if err == nil && len(docs) > 0 && docs[0].StorageKey.Valid {
		storageKey = docs[0].StorageKey.String
	}
	if storageKey == "" {
		http.NotFound(w, r)
		return
	}

	data, ct, err := storage.Default().Get(ctx, storageKey)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct == "" {
		ct = k.ContentType.String
	}

	disposition := "inline"
	action := "my_documents.preview"
	if r.URL.Query().Get("download") != "" {
		disposition = "attachment"
		action = "my_documents.download"
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       action,
		ResourceType: "knowledge",
		ResourceID:   k.ID.String(),
	})
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", disposition+"; filename=\""+filepath.Base(k.Name)+"\"")
	_, _ = w.Write(data)
}

// DeleteMyKnowledge removes a personal document: DB row(s) + object storage.
func DeleteMyKnowledge(w http.ResponseWriter, r *http.Request) {
	userIDStr, err := auth.CurrentUserID(r.Context())
	if err != nil || userIDStr == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil || userID == uuid.Nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid user")
		return
	}
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	queries := db.New(db.Pool)
	k, err := queries.GetKnowledgeByOwner(r.Context(), db.GetKnowledgeByOwnerParams{
		ID:          docID,
		OwnerUserID: uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ctx := r.Context()
	docs, err := queries.ListKnowledgeDocuments(ctx, k.ID)
	if err == nil {
		for _, d := range docs {
			if d.StorageKey.Valid && d.StorageKey.String != "" {
				_ = storage.Default().Delete(ctx, d.StorageKey.String)
			}
			_, _ = queries.DeleteKnowledgeDocument(ctx, d.ID)
		}
	}
	if _, err := queries.DeleteKnowledgeByOwner(ctx, db.DeleteKnowledgeByOwnerParams{
		ID:          k.ID,
		OwnerUserID: uuid.NullUUID{UUID: userID, Valid: true},
	}); err != nil {
		httpx.WriteInternalError(w, "handlers/my_documents:delete", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
}

func contentTypeByExt(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".txt":
		return "text/plain"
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
