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

// Chat session CRUD handlers. The message-level operations (list, post,
// attachments view) live in chat_messages.go so each file stays focused
// on one entity.

type ListSessionsResponse struct {
	Sessions []db.GratiaChatSession `json:"sessions"`
}

// ListChatSessions returns the caller's own sessions, newest first.
// Sessions authored by the admin-assistant widget (metadata.source ===
// "admin-assistant-widget") are excluded unless ?include_widget=1 is passed,
// so the widget's internal chats do not clutter the Playground list.
// 100-row cap mirrors the SPA pagination; older sessions are reachable
// via dedicated /history endpoints (out of scope here).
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
		httpx.WriteInternalError(w, "handlers/chat_sessions", err)
		return
	}

	includeWidget := r.URL.Query().Get("include_widget") == "1"
	if !includeWidget {
		filtered := sessions[:0]
		for _, s := range sessions {
			if sessionMetadataSource(s.Metadata) == AdminAssistantSource {
				continue
			}
			filtered = append(filtered, s)
		}
		sessions = filtered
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
	if _, ok := requireSessionOwner(w, r, queries, sessionID); !ok {
		return
	}

	if err := queries.DeleteChatSession(ctx, sessionID); err != nil {
		httpx.WriteInternalError(w, "handlers/chat_sessions", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type PatchSessionRequest struct {
	Title string `json:"title"`
}

// PatchChatSession updates only the title field. An empty title clears
// the override (Valid=false) so the SPA can fall back to its computed
// "first message" preview.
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
	if _, ok := requireSessionOwner(w, r, queries, sessionID); !ok {
		return
	}

	if err := queries.UpdateChatSessionTitle(ctx, db.UpdateChatSessionTitleParams{
		ID:    sessionID,
		Title: pgtype.Text{String: req.Title, Valid: req.Title != ""},
	}); err != nil {
		httpx.WriteInternalError(w, "handlers/chat_sessions", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
