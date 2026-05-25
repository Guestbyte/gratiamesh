package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"

	"gratia/internal/auth"
	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/storage"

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
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user")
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
	session, err := queries.GetChatSessionByID(ctx, sessionID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "session not found")
		return
	}
	if session.UserID != uid {
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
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
		UserID:      uid,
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
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	att, err := queries.GetChatAttachmentByID(ctx, attID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	session, err := queries.GetChatSessionByID(ctx, att.SessionID)
	if err != nil || session.UserID != uid {
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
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
	w.Header().Set("Content-Disposition", "inline; filename=\""+filepath.Base(att.FileName)+"\"")
	_, _ = w.Write(data)
}
