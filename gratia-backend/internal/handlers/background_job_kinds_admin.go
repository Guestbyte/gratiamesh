package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobcontrol"

	"github.com/go-chi/chi/v5"
)

func ListBackgroundJobKindsAdmin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	items, err := jobcontrol.ListPolicies(ctx, q)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_job_kinds_admin", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
}

func PatchBackgroundJobKindAdmin(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	if kind == "" {
		httpx.WriteError(w, http.StatusBadRequest, "kind required")
		return
	}
	var body struct {
		Paused bool `json:"paused"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	row, err := jobcontrol.SetPaused(ctx, q, kind, body.Paused)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_job_kinds_admin", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"kind":         row.Kind,
		"paused":       row.Paused,
		"pause_reason": row.PauseReason,
		"paused_by":    row.PausedBy,
	})
}
