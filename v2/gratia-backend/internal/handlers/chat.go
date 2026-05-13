package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type CreateSessionResponse struct {
	SessionID uuid.UUID `json:"session_id"`
}

type CreateSessionRequest struct {
	AgentID string `json:"agent_id"`
	Title   string `json:"title,omitempty"`
}

func CreateChatSession(w http.ResponseWriter, r *http.Request) {
	var req CreateSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}

	agentID, err := uuid.Parse(req.AgentID)
	if err != nil {
		http.Error(w, `{"error":"invalid agent_id"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	
	var userID uuid.UUID
	if ctx.Value("user_id") != nil {
		if uid, ok := ctx.Value("user_id").(uuid.UUID); ok {
			userID = uid
		}
	} else {
		userID = uuid.MustParse("00000000-0000-0000-0000-000000000000")
	}

	queries := db.New(db.Pool)

	session, err := queries.CreateChatSession(ctx, db.CreateChatSessionParams{
		UserID:  userID,
		AgentID: agentID,
		Title:   pgtype.Text{String: req.Title, Valid: req.Title != ""},
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(CreateSessionResponse{SessionID: session.ID})
}

func GetChatSession(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	session, err := queries.GetChatSessionByID(ctx, sessionID)
	if err != nil {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(session)
}
