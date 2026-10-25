package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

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
	Total    int64                  `json:"total"`
	HasMore  bool                   `json:"has_more"`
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

	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			if n > 100 {
				n = 100
			}
			limit = n
		}
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = n
		}
	}

	total, err := queries.CountChatSessionsByUser(ctx, userID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_sessions", err)
		return
	}

	sessions, err := queries.ListChatSessions(ctx, db.ListChatSessionsParams{
		UserID: userID,
		Limit:  int32(limit),
		Offset: int32(offset),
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

	hasMore := int64(offset+len(sessions)) < total

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ListSessionsResponse{
		Sessions: sessions,
		Total:    total,
		HasMore:  hasMore,
	})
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
	Title  *string `json:"title"`
	Pinned *bool   `json:"pinned"`
}

// PatchChatSession updates title and/or pinned flag in session metadata.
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
	if req.Title == nil && req.Pinned == nil {
		httpx.WriteError(w, http.StatusBadRequest, "no fields to update")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	sess, ok := requireSessionOwner(w, r, queries, sessionID)
	if !ok {
		return
	}

	if req.Title != nil {
		title := *req.Title
		if err := queries.UpdateChatSessionTitle(ctx, db.UpdateChatSessionTitleParams{
			ID:    sessionID,
			Title: pgtype.Text{String: title, Valid: title != ""},
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/chat_sessions", err)
			return
		}
	}

	if req.Pinned != nil {
		meta := mergeSessionMetadataBool(sess.Metadata, "pinned", *req.Pinned)
		if err := queries.UpdateChatSessionMetadata(ctx, db.UpdateChatSessionMetadataParams{
			ID:       sessionID,
			Metadata: meta,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/chat_sessions", err)
			return
		}
	}

	w.WriteHeader(http.StatusNoContent)
}
