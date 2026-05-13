package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"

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
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		http.Error(w, `{"error":"invalid user"}`, http.StatusBadRequest)
		return
	}

	sessions, err := queries.ListChatSessions(ctx, db.ListChatSessionsParams{
		UserID: userID,
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ListSessionsResponse{Sessions: sessions})
}

func DeleteChatSession(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if err := queries.DeleteChatSession(ctx, sessionID); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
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
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	var req PatchSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if err := queries.UpdateChatSessionTitle(ctx, db.UpdateChatSessionTitleParams{
		ID:    sessionID,
		Title: pgtype.Text{String: req.Title, Valid: req.Title != ""},
	}); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type ListMessagesResponse struct {
	Messages []db.GratiaChatMessage `json:"messages"`
}

func ListChatMessages(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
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
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ListMessagesResponse{Messages: messages})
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
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	var req PostMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	session, err := queries.GetChatSessionByID(ctx, sessionID)
	if err != nil {
		http.Error(w, `{"error":"session not found"}`, http.StatusNotFound)
		return
	}

	lastOrd, err := queries.GetLastOrdForSession(ctx, sessionID)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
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
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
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
