package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Chat message handlers (list + post). Lives separate from chat_sessions.go
// so the file stays under the LOC cap and each entity owns one file.

type chatMessageView struct {
	ID          uuid.UUID           `json:"id"`
	SessionID   uuid.UUID           `json:"session_id"`
	Ord         int32               `json:"ord"`
	Role        string              `json:"role"`
	Content     string              `json:"content"`
	Attachments []map[string]string `json:"attachments,omitempty"`
	CreatedAt   interface{}         `json:"created_at,omitempty"`
}

type ListMessagesResponse struct {
	Messages []chatMessageView `json:"messages"`
}

// ListChatMessages returns the message history for a session. The 1000-row
// cap matches the SPA's lazy-load window; older messages can be reached
// with the dedicated cursor endpoint (not implemented here).
func ListChatMessages(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	if _, ok := requireSessionOwner(w, r, queries, sessionID); !ok {
		return
	}

	messages, err := queries.ListChatMessages(ctx, db.ListChatMessagesParams{
		SessionID: sessionID,
		Limit:     1000,
		Offset:    0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_messages", err)
		return
	}

	views := make([]chatMessageView, 0, len(messages))
	for _, m := range messages {
		views = append(views, chatMessageView{
			ID:          m.ID,
			SessionID:   m.SessionID,
			Ord:         m.Ord,
			Role:        m.Role,
			Content:     m.Content,
			Attachments: chatmedia.AttachmentSummaryForMessage(ctx, queries, m.ID),
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ListMessagesResponse{Messages: views})
}

type PostMessageRequest struct {
	Content string `json:"content"`
}

type PostMessageResponse struct {
	MessageID uuid.UUID `json:"message_id"`
}

// PostChatMessage appends a "user" message to an existing session without
// triggering an LLM call. Used by the SPA to persist a draft before the
// streaming endpoint kicks in.
func PostChatMessage(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req PostMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	session, ok := requireSessionOwner(w, r, queries, sessionID)
	if !ok {
		return
	}

	lastOrd, err := queries.GetLastOrdForSession(ctx, sessionID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_messages", err)
		return
	}

	_, err = queries.InsertChatMessage(ctx, db.InsertChatMessageParams{
		SessionID: sessionID,
		Ord:       ordNext(lastOrd),
		Role:      "user",
		Content:   req.Content,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_messages", err)
		return
	}

	_ = queries.UpdateChatSessionActivity(ctx, db.UpdateChatSessionActivityParams{
		ID:           sessionID,
		MessageCount: session.MessageCount + 1,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(PostMessageResponse{MessageID: sessionID})
}
