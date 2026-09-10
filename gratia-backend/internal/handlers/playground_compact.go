package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/agents/memory"
	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type compactSessionRequest struct {
	KeepRecentMessages *int `json:"keep_recent_messages"`
}

// CompactPlaygroundSession appends an extractive session summary for older turns.
func CompactPlaygroundSession(w http.ResponseWriter, r *http.Request) {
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
	var req compactSessionRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid json")
			return
		}
	}
	keep := 12
	if req.KeepRecentMessages != nil && *req.KeepRecentMessages > 0 {
		keep = *req.KeepRecentMessages
	}
	store := memory.NewPostgresMessageStore(queries)
	res, err := contextpolicy.CompactSession(ctx, store, sessionID, keep)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/playground_compact", err)
		return
	}
	if res.Compacted {
		audit.Record(ctx, queries, audit.Event{
			Action:       "compact",
			ResourceType: "chat_session",
			ResourceID:   sessionID.String(),
			Summary:      "compacted session via playground API",
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":           true,
		"compacted":    res.Compacted,
		"messageCount": res.MessageCount,
		"keepRecent":   res.KeepRecent,
	})
}
