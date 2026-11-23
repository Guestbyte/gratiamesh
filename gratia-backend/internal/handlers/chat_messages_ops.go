package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Message-edit operations for the end-user chat (/app):
//   - UpdateChatMessage   — rewrite a message's content (edit-regenerate, G1).
//   - TruncateChatMessages — delete all messages after a given user message so
//     the history "forks" from an edited prompt (G1).
//
// Parity: docs/PLAN_END_USER_CHAT_PARITY.md G1.

type UpdateMessageRequest struct {
	Content string `json:"content"`
}

// UpdateChatMessage replaces a message's content and returns the updated row.
func UpdateChatMessage(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	msgID, err := uuid.Parse(chi.URLParam(r, "msgId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid message id")
		return
	}

	var req UpdateMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Content = strings.TrimSpace(req.Content)
	if req.Content == "" {
		httpx.WriteError(w, http.StatusBadRequest, "content cannot be empty")
		return
	}

	queries := db.New(db.Pool)
	if _, ok := requireSessionOwner(w, r, queries, sessionID); !ok {
		return
	}

	msg, err := queries.UpdateChatMessageContent(r.Context(), db.UpdateChatMessageContentParams{
		ID:        msgID,
		SessionID: sessionID,
		Content:   req.Content,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_messages_ops", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(msg)
}

type TruncateMessagesRequest struct {
	MessageID string `json:"message_id"`
}

// TruncateChatMessages deletes every message after the given user message
// (pivot), clearing the model context window and leaving the edited prompt as
// the boundary for regeneration. Returns the kept ordinal.
func TruncateChatMessages(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req TruncateMessagesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	msgID, err := uuid.Parse(req.MessageID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid message_id")
		return
	}

	queries := db.New(db.Pool)
	if _, ok := requireSessionOwner(w, r, queries, sessionID); !ok {
		return
	}

	ctx := r.Context()
	pivot, err := queries.GetChatMessageByID(ctx, msgID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_messages_ops", err)
		return
	}
	if pivot.SessionID != sessionID || pivot.Role != "user" {
		httpx.WriteError(w, http.StatusBadRequest, "message is not a user turn in this session")
		return
	}

	if err := queries.DeleteChatMessagesAfterOrd(ctx, db.DeleteChatMessagesAfterOrdParams{
		SessionID: sessionID,
		Ord:       pivot.Ord,
	}); err != nil {
		httpx.WriteInternalError(w, "handlers/chat_messages_ops", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"kept_ord": pivot.Ord})
}
