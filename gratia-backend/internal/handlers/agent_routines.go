package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/knowledgesvc"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func validRoutinePreset(p string) bool {
	switch strings.TrimSpace(p) {
	case "15m", "1h", "6h", "24h":
		return true
	default:
		return false
	}
}

// AdminListAgentRoutines handles GET /api/v1/admin/agent-routines.
func AdminListAgentRoutines(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Pool.Query(r.Context(),
		`SELECT id, name, agent_id, owner_user_id, prompt, schedule_preset, enabled, allow_sandbox_exec, last_run_id, last_run_at, next_run_at, created_at, updated_at FROM gratia.agent_routines ORDER BY created_at DESC LIMIT 200`,
	)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_routines", err)
		return
	}
	defer rows.Close()
	items := make([]jobs.AgentRoutine, 0)
	for rows.Next() {
		var it jobs.AgentRoutine
		if err := rows.Scan(&it.ID, &it.Name, &it.AgentID, &it.OwnerUserID, &it.Prompt, &it.SchedulePreset, &it.Enabled, &it.AllowSandboxExec, &it.LastRunID, &it.LastRunAt, &it.NextRunAt, &it.CreatedAt, &it.UpdatedAt); err == nil {
			items = append(items, it)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"routines": items})
}

type upsertAgentRoutineReq struct {
	Name             string `json:"name"`
	AgentID          string `json:"agent_id"`
	Prompt           string `json:"prompt"`
	SchedulePreset   string `json:"schedule_preset"`
	Enabled          *bool  `json:"enabled"`
	AllowSandboxExec bool   `json:"allow_sandbox_exec"`
}

// AdminCreateAgentRoutine handles POST /api/v1/admin/agent-routines.
func AdminCreateAgentRoutine(w http.ResponseWriter, r *http.Request) {
	var in upsertAgentRoutineReq
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.SchedulePreset = strings.TrimSpace(in.SchedulePreset)
	if in.Name == "" || in.Prompt == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name and prompt are required")
		return
	}
	if !validRoutinePreset(in.SchedulePreset) {
		httpx.WriteError(w, http.StatusBadRequest, "schedule_preset must be one of: 15m, 1h, 6h, 24h")
		return
	}
	agentID, err := uuid.Parse(strings.TrimSpace(in.AgentID))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent_id")
		return
	}
	ctx := r.Context()
	uidStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	ownerID, err := uuid.Parse(uidStr)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid user")
		return
	}
	queries := db.New(db.Pool)
	if in.AllowSandboxExec && !isSandboxAdmin(r, queries, ownerID) {
		httpx.WriteError(w, http.StatusForbidden, "sandboxes.agent_enable permission required for allow_sandbox_exec")
		return
	}
	if _, err := queries.GetAgentByID(ctx, agentID); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "agent not found")
		return
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var nextRun *time.Time
	if enabled {
		nt := knowledgesvc.ComputeNextSyncAt(in.SchedulePreset)
		if nt.Valid {
			t := nt.Time
			nextRun = &t
		}
	}
	var out jobs.AgentRoutine
	err = db.Pool.QueryRow(ctx,
		`INSERT INTO gratia.agent_routines (name, agent_id, owner_user_id, prompt, schedule_preset, enabled, allow_sandbox_exec, next_run_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id, name, agent_id, owner_user_id, prompt, schedule_preset, enabled, allow_sandbox_exec, last_run_id, last_run_at, next_run_at, created_at, updated_at`,
		in.Name, agentID, ownerID, in.Prompt, in.SchedulePreset, enabled, in.AllowSandboxExec, nextRun,
	).Scan(&out.ID, &out.Name, &out.AgentID, &out.OwnerUserID, &out.Prompt, &out.SchedulePreset, &out.Enabled, &out.AllowSandboxExec, &out.LastRunID, &out.LastRunAt, &out.NextRunAt, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_routines", err)
		return
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "agent_routine.created",
		ResourceType: "agent_routine",
		ResourceID:   out.ID.String(),
		ResourceName: out.Name,
		Summary:      out.SchedulePreset,
		Detail:       map[string]any{"agent_id": out.AgentID.String(), "allow_sandbox_exec": out.AllowSandboxExec},
	})
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// AdminUpdateAgentRoutine handles PUT /api/v1/admin/agent-routines/{id}.
func AdminUpdateAgentRoutine(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid routine id")
		return
	}
	var in upsertAgentRoutineReq
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.SchedulePreset = strings.TrimSpace(in.SchedulePreset)
	if in.Name == "" || in.Prompt == "" || !validRoutinePreset(in.SchedulePreset) {
		httpx.WriteError(w, http.StatusBadRequest, "name, prompt, and valid schedule_preset (15m|1h|6h|24h) are required")
		return
	}
	ctx := r.Context()
	uidStr, _ := auth.CurrentUserID(ctx)
	ownerID, _ := uuid.Parse(uidStr)
	queries := db.New(db.Pool)
	if in.AllowSandboxExec && !isSandboxAdmin(r, queries, ownerID) {
		httpx.WriteError(w, http.StatusForbidden, "sandboxes.agent_enable permission required for allow_sandbox_exec")
		return
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var nextRun *time.Time
	if enabled {
		nt := knowledgesvc.ComputeNextSyncAt(in.SchedulePreset)
		if nt.Valid {
			t := nt.Time
			nextRun = &t
		}
	}
	var out jobs.AgentRoutine
	err = db.Pool.QueryRow(ctx,
		`UPDATE gratia.agent_routines SET name=$2, prompt=$3, schedule_preset=$4, enabled=$5, allow_sandbox_exec=$6, next_run_at=$7, updated_at=now() WHERE id=$1 RETURNING id, name, agent_id, owner_user_id, prompt, schedule_preset, enabled, allow_sandbox_exec, last_run_id, last_run_at, next_run_at, created_at, updated_at`,
		id, in.Name, in.Prompt, in.SchedulePreset, enabled, in.AllowSandboxExec, nextRun,
	).Scan(&out.ID, &out.Name, &out.AgentID, &out.OwnerUserID, &out.Prompt, &out.SchedulePreset, &out.Enabled, &out.AllowSandboxExec, &out.LastRunID, &out.LastRunAt, &out.NextRunAt, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteError(w, http.StatusNotFound, "routine not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/agent_routines", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// AdminDeleteAgentRoutine handles DELETE /api/v1/admin/agent-routines/{id}.
func AdminDeleteAgentRoutine(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid routine id")
		return
	}
	tag, err := db.Pool.Exec(r.Context(), `DELETE FROM gratia.agent_routines WHERE id = $1`, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_routines", err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.WriteError(w, http.StatusNotFound, "routine not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// AdminRunAgentRoutineNow handles POST /api/v1/admin/agent-routines/{id}/run-now.
func AdminRunAgentRoutineNow(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid routine id")
		return
	}
	ctx := r.Context()
	var routine jobs.AgentRoutine
	err = db.Pool.QueryRow(ctx,
		`SELECT id, name, agent_id, owner_user_id, prompt, schedule_preset, enabled, allow_sandbox_exec FROM gratia.agent_routines WHERE id = $1`,
		id,
	).Scan(&routine.ID, &routine.Name, &routine.AgentID, &routine.OwnerUserID, &routine.Prompt, &routine.SchedulePreset, &routine.Enabled, &routine.AllowSandboxExec)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteError(w, http.StatusNotFound, "routine not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/agent_routines", err)
		return
	}
	runID, err := jobs.EnqueueAgentRoutineRun(ctx, db.Pool, db.New(db.Pool), routine)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"run_id": runID.String()})
}
