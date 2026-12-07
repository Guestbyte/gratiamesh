package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"gratia/internal/agentversions"
	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
)

// auditAgentHalt records the owner's stop/resume decision (W2: halt authority must be traceable).
func auditAgentHalt(ctx context.Context, q *db.Queries, agent db.GratiaAgent) {
	action, summary := "halt", "halted agent (enabled=false)"
	if agent.Enabled {
		action, summary = "resume", "resumed agent (enabled=true)"
	}
	audit.Record(ctx, q, audit.Event{
		Action: action, ResourceType: "agent",
		ResourceID: agent.ID.String(), ResourceName: agent.Indicator, Summary: summary,
	})
}

// SetAgentEnabledHandler PATCH /api/v1/agents/{id}/enabled {"enabled":bool}
// One-click halt/resume that does not touch the rest of the agent form.
func SetAgentEnabledHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAgentID(w, r)
	if !ok {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
		httpx.WriteError(w, http.StatusBadRequest, "enabled (bool) required")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	existing, err := q.GetAgentByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	agent, err := q.SetAgentEnabled(ctx, db.SetAgentEnabledParams{ID: id, Enabled: *req.Enabled})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents-halt", err)
		return
	}
	if existing.Enabled != agent.Enabled {
		auditAgentHalt(ctx, q, agent)
		agentversions.LegacyUpdate(ctx, q, agent)
	}
	writeAgentJSON(w, http.StatusOK, ctx, agent)
}
