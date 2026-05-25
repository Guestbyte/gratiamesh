package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"gratia/internal/auth"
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
		DownloadURL: "/api/v1/chat/attachments/" + row.ID.String(),
	})
}

// GetChatAttachment streams an attachment from object storage.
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

	data, ct, err := loadObjectOrDB(ctx, att.StorageKey, "", nil)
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

func loadObjectOrDB(ctx context.Context, storageKey string, fallbackMIME string, dbBytes []byte) ([]byte, string, error) {
	if storageKey != "" && storage.Default().Enabled() {
		return storage.Default().Get(ctx, storageKey)
	}
	if len(dbBytes) > 0 {
		return dbBytes, fallbackMIME, nil
	}
	return nil, "", storage.ErrDisabled
}

func linkAttachmentsToMessage(ctx context.Context, queries *db.Queries, sessionID, messageID uuid.UUID, attachmentIDs []uuid.UUID) {
	for _, aid := range attachmentIDs {
		if _, err := queries.GetChatAttachmentForSession(ctx, db.GetChatAttachmentForSessionParams{
			ID:        aid,
			SessionID: sessionID,
		}); err != nil {
			continue
		}
		_ = queries.LinkChatAttachmentToMessage(ctx, db.LinkChatAttachmentToMessageParams{
			ID:        aid,
			MessageID: uuid.NullUUID{UUID: messageID, Valid: true},
		})
	}
}

func attachmentSummaryForMessage(ctx context.Context, queries *db.Queries, messageID uuid.UUID) []map[string]string {
	rows, err := queries.ListChatAttachmentsByMessage(ctx, uuid.NullUUID{UUID: messageID, Valid: true})
	if err != nil {
		return nil
	}
	out := make([]map[string]string, 0, len(rows))
	for _, a := range rows {
		out = append(out, map[string]string{
			"id":           a.ID.String(),
			"file_name":    a.FileName,
			"content_type": a.ContentType,
			"download_url": "/api/v1/chat/attachments/" + a.ID.String(),
		})
	}
	return out
}

func lastMessageIDForSession(ctx context.Context, queries *db.Queries, sessionID uuid.UUID, role string) uuid.UUID {
	msgs, err := queries.ListChatMessages(ctx, db.ListChatMessagesParams{
		SessionID: sessionID,
		Limit:     1000,
		Offset:    0,
	})
	if err != nil {
		return uuid.Nil
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == role {
			return msgs[i].ID
		}
	}
	return uuid.Nil
}

func parseAttachmentIDs(raw []string) []uuid.UUID {
	var ids []uuid.UUID
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		id, err := uuid.Parse(s)
		if err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
