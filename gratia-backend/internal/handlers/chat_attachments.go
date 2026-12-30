package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"

	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/storage"
	"gratia/internal/tools"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const maxChatAttachmentBytes = 25 << 20 // 25 MiB

type chatAttachmentResponse struct {
	ID          uuid.UUID `json:"id"`
	SessionID   uuid.UUID `json:"session_id"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	FileSize    int64     `json:"file_size"`
	DownloadURL string    `json:"download_url"`
}

// UploadChatAttachment stores a file in object storage for a chat session.
// Pure transport: parses multipart, enforces size/session ownership, then
// delegates the actual persistence to the storage and DB layers.
func UploadChatAttachment(w http.ResponseWriter, r *http.Request) {
	if !storage.Default().Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage not configured")
		return
	}
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid session id")
		return
	}

	if err := r.ParseMultipartForm(maxChatAttachmentBytes + 1024); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid multipart")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "file required")
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, maxChatAttachmentBytes+1))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "read failed")
		return
	}
	if len(raw) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "empty file")
		return
	}
	if len(raw) > maxChatAttachmentBytes {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "file too large (max 25 MB)")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	session, ok := requireSessionOwner(w, r, queries, sessionID)
	if !ok {
		return
	}

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	attID := uuid.New()
	objectKey := storage.Key(storage.PrefixChat, sessionID.String()+"/"+attID.String(), header.Filename)
	if err := storage.Default().Put(ctx, objectKey, contentType, raw); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "storage upload failed")
		return
	}

	row, err := queries.CreateChatAttachment(ctx, db.CreateChatAttachmentParams{
		ID:          attID,
		SessionID:   sessionID,
		UserID:      session.UserID,
		FileName:    header.Filename,
		ContentType: contentType,
		FileSize:    int64(len(raw)),
		StorageKey:  objectKey,
	})
	if err != nil {
		_ = storage.Default().Delete(ctx, objectKey)
		httpx.WriteInternalError(w, "handlers/chat_attachments", err)
		return
	}

	// Approved design: every file uploaded to a chat is kept in the user's My Documents.
	tools.ArchiveChatAttachmentBestEffort(ctx, queries, row)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(chatAttachmentResponse{
		ID:          row.ID,
		SessionID:   row.SessionID,
		FileName:    row.FileName,
		ContentType: row.ContentType,
		FileSize:    row.FileSize,
		DownloadURL: chatmedia.DownloadURLPrefix + row.ID.String(),
	})
}

// GetChatAttachment streams an attachment from object storage with an
// inline Content-Disposition so browsers render images/PDFs in place.
func GetChatAttachment(w http.ResponseWriter, r *http.Request) {
	attID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	att, err := queries.GetChatAttachmentByID(ctx, attID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, ok := requireSessionOwner(w, r, queries, att.SessionID); !ok {
		return
	}

	data, ct, err := chatmedia.LoadObjectOrDB(ctx, att.StorageKey, "", nil)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct == "" {
		ct = att.ContentType
	}
	w.Header().Set("Content-Type", ct)
	disp := "inline"
	if r.URL.Query().Get("download") == "1" {
		disp = "attachment"
	}
	w.Header().Set("Content-Disposition", disp+"; filename=\""+filepath.Base(att.FileName)+"\"")
	_, _ = w.Write(data)
}
