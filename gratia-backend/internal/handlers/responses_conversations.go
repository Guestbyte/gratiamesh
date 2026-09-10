package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/responses"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// CreateConversation handles POST /v1/conversations.
func CreateConversation(w http.ResponseWriter, r *http.Request) {
	userID, ok := responsesUserID(w, r)
	if !ok {
		return
	}
	raw, _ := io.ReadAll(r.Body)
	var payload struct {
		Metadata json.RawMessage `json:"metadata"`
		AgentID  string          `json:"agent_id"`
	}
	_ = json.Unmarshal(raw, &payload)

	var agentID uuid.NullUUID
	if s := strings.TrimSpace(payload.AgentID); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			writeResponsesError(w, http.StatusBadRequest, "invalid agent_id")
			return
		}
		agentID = uuid.NullUUID{UUID: id, Valid: true}
	}

	meta := payload.Metadata
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	queries := db.New(db.Pool)
	conv, err := responses.CreateConversation(r.Context(), queries, userID, agentID, meta)
	if err != nil {
		writeResponsesError(w, http.StatusInternalServerError, err.Error())
		return
	}
	body, _ := responses.ConversationToJSON(conv, 0)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// GetConversation handles GET /v1/conversations/{id}.
func GetConversation(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	userID, ok := responsesUserID(w, r)
	if !ok {
		return
	}
	queries := db.New(db.Pool)
	conv, err := responses.GetConversationForUser(r.Context(), queries, id, userID)
	if err != nil {
		if err == responses.ErrConversationNotFound {
			writeResponsesError(w, http.StatusNotFound, "conversation not found")
			return
		}
		writeResponsesError(w, http.StatusInternalServerError, err.Error())
		return
	}
	items, _ := queries.ListConversationItems(r.Context(), conv.ID)
	body, _ := responses.ConversationToJSON(conv, len(items))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// DeleteConversation handles DELETE /v1/conversations/{id}.
func DeleteConversation(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	userID, ok := responsesUserID(w, r)
	if !ok {
		return
	}
	queries := db.New(db.Pool)
	if err := queries.DeleteConversationByPublicIDForUser(r.Context(), db.DeleteConversationByPublicIDForUserParams{
		PublicID: id,
		UserID:   userID,
	}); err != nil {
		writeResponsesError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"id":"` + id + `","object":"conversation.deleted","deleted":true}`))
}

// silence import
var _ = auth.CurrentUserID
