package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ListPendingHITL returns tool calls waiting for an operator.
func ListPendingHITL(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	rows, err := queries.ListPendingHITLRequests(r.Context(), 50)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/hitl", err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := map[string]any{
			"id":          row.ID.String(),
			"agentId":     row.AgentID.String(),
			"toolName":    row.ToolName,
			"riskTier":    row.RiskTier,
			"argsPreview": row.ArgsPreview,
			"expiresAt":   row.ExpiresAt,
			"createdAt":   row.CreatedAt,
		}
		if row.RunID.Valid {
			item["runId"] = row.RunID.UUID.String()
		}
		items = append(items, item)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// DecideHITL approves or rejects a pending tool call.
func DecideHITL(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Decision string `json:"decision"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	status := ""
	switch body.Decision {
	case "approve", "approved":
		status = "approved"
	case "reject", "rejected":
		status = "rejected"
	default:
		httpx.WriteError(w, http.StatusBadRequest, "decision must be approve or reject")
		return
	}
	var decidedBy uuid.NullUUID
	if raw, err := auth.CurrentUserID(r.Context()); err == nil {
		if uid, perr := uuid.Parse(raw); perr == nil {
			decidedBy = uuid.NullUUID{UUID: uid, Valid: true}
		}
	}
	queries := db.New(db.Pool)
	row, err := queries.DecideHITLRequest(r.Context(), db.DecideHITLRequestParams{
		ID:        id,
		Status:    status,
		DecidedBy: decidedBy,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusConflict, "request is not pending")
			return
		}
		httpx.WriteInternalError(w, "handlers/hitl", err)
		return
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action:       "hitl_" + status,
		ResourceType: "hitl_request",
		ResourceID:   row.ID.String(),
		ResourceName: row.ToolName,
		Summary:      "operator " + status + " tool " + row.ToolName,
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"id":     row.ID.String(),
		"status": row.Status,
	})
}
