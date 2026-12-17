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
		Paused     *bool  `json:"paused"`
		MaxRunning *int32 `json:"max_running"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if body.Paused == nil && body.MaxRunning == nil {
		httpx.WriteError(w, http.StatusBadRequest, "paused or max_running required")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	var row db.GratiaBackgroundJobKindPolicy
	var err error
	if body.Paused != nil {
		row, err = jobcontrol.SetPaused(ctx, q, kind, *body.Paused)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/background_job_kinds_admin", err)
			return
		}
	}
	if body.MaxRunning != nil {
		// Pointer to value: omit field = no change; JSON null not used (send omitted).
		// To clear to unlimited, send max_running: 0 → treated as unlimited below.
		var mr *int32
		if *body.MaxRunning > 0 {
			mr = body.MaxRunning
		}
		row, err = jobcontrol.SetMaxRunning(ctx, q, kind, mr)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/background_job_kinds_admin", err)
			return
		}
	}
	out := map[string]any{
		"kind":         row.Kind,
		"paused":       row.Paused,
		"pause_reason": row.PauseReason,
		"paused_by":    row.PausedBy,
	}
	if row.MaxRunning.Valid {
		out["max_running"] = row.MaxRunning.Int32
	} else {
		out["max_running"] = nil
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
