package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type ListSessionsResponse struct {
	Sessions []db.GratiaChatSession `json:"sessions"`
}

func ListChatSessions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	userIDStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user")
		return
	}

	sessions, err := queries.ListChatSessions(ctx, db.ListChatSessionsParams{
		UserID: userID,
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_extended", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ListSessionsResponse{Sessions: sessions})
}

func DeleteChatSession(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if err := queries.DeleteChatSession(ctx, sessionID); err != nil {
		httpx.WriteInternalError(w, "handlers/chat_extended", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type PatchSessionRequest struct {
	Title string `json:"title"`
}

func PatchChatSession(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req PatchSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if err := queries.UpdateChatSessionTitle(ctx, db.UpdateChatSessionTitleParams{
		ID:    sessionID,
		Title: pgtype.Text{String: req.Title, Valid: req.Title != ""},
	}); err != nil {
		httpx.WriteInternalError(w, "handlers/chat_extended", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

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

func ListChatMessages(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	messages, err := queries.ListChatMessages(ctx, db.ListChatMessagesParams{
		SessionID: sessionID,
		Limit:     1000,
		Offset:    0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_extended", err)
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
			Attachments: attachmentSummaryForMessage(ctx, queries, m.ID),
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

	session, err := queries.GetChatSessionByID(ctx, sessionID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "session not found")
		return
	}

	lastOrd, err := queries.GetLastOrdForSession(ctx, sessionID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_extended", err)
		return
	}

	var nextOrd int32
	switch v := lastOrd.(type) {
	case int32:
		nextOrd = v + 1
	case int64:
		nextOrd = int32(v) + 1
	case int:
		nextOrd = int32(v) + 1
	default:
		nextOrd = 1
	}

	_, err = queries.InsertChatMessage(ctx, db.InsertChatMessageParams{
		SessionID: sessionID,
		Ord:       nextOrd,
		Role:      "user",
		Content:   req.Content,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_extended", err)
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
