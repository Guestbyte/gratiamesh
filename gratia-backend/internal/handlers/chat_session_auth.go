package handlers

import (
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/google/uuid"
)

// requireSessionOwner loads a chat session and verifies the caller owns it.
func requireSessionOwner(w http.ResponseWriter, r *http.Request, queries *db.Queries, sessionID uuid.UUID) (db.GratiaChatSession, bool) {
	ctx := r.Context()
	userIDStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return db.GratiaChatSession{}, false
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user")
		return db.GratiaChatSession{}, false
	}

	session, err := queries.GetChatSessionByID(ctx, sessionID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return db.GratiaChatSession{}, false
	}
	if session.UserID != userID {
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
		return db.GratiaChatSession{}, false
	}
	return session, true
}
