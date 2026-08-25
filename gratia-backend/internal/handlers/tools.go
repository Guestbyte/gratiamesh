package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type ToolRequest struct {
	Name        string          `json:"name"`
	ToolType    string          `json:"tool_type"`
	Description string          `json:"description,omitempty"`
	Config      json.RawMessage `json:"config,omitempty"`
	Enabled     bool            `json:"enabled"`
}

func ListTools(w http.ResponseWriter, r *http.Request) {
	items, err := db.New(db.Pool).ListTools(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	writeToolsJSON(w, items)
}

func CreateTool(w http.ResponseWriter, r *http.Request) {
	var req ToolRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	cfg := req.Config
	if len(cfg) == 0 {
		cfg = []byte("{}")
	}
	tool, err := db.New(db.Pool).CreateTool(r.Context(), db.CreateToolParams{
		Name: req.Name, ToolType: req.ToolType,
		Description: pgtype.Text{String: req.Description, Valid: req.Description != ""},
		Config:      cfg, Enabled: req.Enabled,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	audit.Record(r.Context(), db.New(db.Pool), audit.Event{
		Action: "create", ResourceType: "tool",
		ResourceID: tool.ID.String(), ResourceName: tool.Name,
		Summary: "created tool via API",
	})
	writeToolJSON(w, http.StatusCreated, tool)
}

func GetTool(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	tool, err := db.New(db.Pool).GetToolByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	writeToolJSON(w, http.StatusOK, tool)
}

func UpdateTool(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req ToolRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	cfg := req.Config
	if len(cfg) == 0 {
		cfg = []byte("{}")
	}
	tool, err := db.New(db.Pool).UpdateTool(r.Context(), db.UpdateToolParams{
		ID: id, Name: req.Name, ToolType: req.ToolType,
		Description: pgtype.Text{String: req.Description, Valid: req.Description != ""},
		Config:      cfg, Enabled: req.Enabled,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	audit.Record(r.Context(), db.New(db.Pool), audit.Event{
		Action: "update", ResourceType: "tool",
		ResourceID: tool.ID.String(), ResourceName: tool.Name,
		Summary: "updated tool via API",
	})
	writeToolJSON(w, http.StatusOK, tool)
}

func DeleteTool(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := db.New(db.Pool).DeleteTool(r.Context(), id); err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	audit.Record(r.Context(), db.New(db.Pool), audit.Event{
		Action: "delete", ResourceType: "tool",
		ResourceID: id.String(), Summary: "deleted tool via API",
	})
	w.WriteHeader(http.StatusNoContent)
}

type SetAgentToolsRequest struct {
	ToolIDs []uuid.UUID `json:"tool_ids"`
}

func GetAgentTools(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	tools, err := db.New(db.Pool).ListToolsForAgent(r.Context(), agentID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	writeToolsJSON(w, tools)
}

func SetAgentTools(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	var req SetAgentToolsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	_ = q.ClearAgentTools(ctx, agentID)
	for _, tid := range req.ToolIDs {
		_ = q.AddAgentTool(ctx, db.AddAgentToolParams{AgentID: agentID, ToolID: tid})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"agent_id": agentID, "tool_ids": req.ToolIDs})
}
