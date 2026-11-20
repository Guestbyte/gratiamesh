package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/tools"
	"gratia/internal/tools/websearch"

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
	GroupID     string          `json:"group_id,omitempty"`
	Tags        []string        `json:"tags,omitempty"`
}

func ListTools(w http.ResponseWriter, r *http.Request) {
	items, err := db.New(db.Pool).ListTools(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	writeToolsJSON(w, r, items)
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
	var err error
	cfg, err = prepareToolConfig(req.ToolType, cfg, nil)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := enforceMCPToolGate(r, req.ToolType, cfg); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	groupID, err := resolveCreateGroupID(r, req.Name, req.GroupID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}
	tool, err := db.New(db.Pool).CreateTool(r.Context(), db.CreateToolParams{
		Name: req.Name, ToolType: req.ToolType,
		Description: pgtype.Text{String: req.Description, Valid: req.Description != ""},
		Config:      cfg, Enabled: req.Enabled,
		GroupID: groupID, Tags: tags,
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
	writeToolJSON(w, http.StatusCreated, r, tool)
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
	writeToolJSON(w, http.StatusOK, r, tool)
}

func UpdateTool(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	existing, err := q.GetToolByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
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
	cfg, err = prepareToolConfig(req.ToolType, cfg, existing.Config)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := enforceMCPToolGate(r, req.ToolType, cfg); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	groupID := existing.GroupID
	if gid, ok := platformGroupForToolName(req.Name); ok {
		groupID = gid
	} else if req.GroupID != "" {
		gid, gerr := resolveWritableGroupID(r, req.GroupID, false)
		if gerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, gerr.Error())
			return
		}
		if err := assertGroupMoveAllowed(ctx, q, existing, gid); err != nil {
			httpx.WriteError(w, http.StatusForbidden, err.Error())
			return
		}
		groupID = gid
	} else if _, wasPlatform := platformGroupForToolName(existing.Name); wasPlatform && !strings.HasPrefix(req.Name, "gm_") {
		// Renamed away from gm_* → move to ungrouped unless client set group_id.
		groupID = ToolGroupUngroupedID
	}
	tags := req.Tags
	if tags == nil {
		tags = existing.Tags
		if tags == nil {
			tags = []string{}
		}
	}
	tool, err := q.UpdateTool(ctx, db.UpdateToolParams{
		ID: id, Name: req.Name, ToolType: req.ToolType,
		Description: pgtype.Text{String: req.Description, Valid: req.Description != ""},
		Config:      cfg, Enabled: req.Enabled,
		GroupID: groupID, Tags: tags,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "update", ResourceType: "tool",
		ResourceID: tool.ID.String(), ResourceName: tool.Name,
		Summary: "updated tool via API",
	})
	InvalidateAllAgentToolSnaps()
	writeToolJSON(w, http.StatusOK, r, tool)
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
	InvalidateAllAgentToolSnaps()
	w.WriteHeader(http.StatusNoContent)
}

type SetAgentToolsRequest struct {
	ToolIDs      []uuid.UUID `json:"tool_ids"`
	ToolGroupIDs []uuid.UUID `json:"tool_group_ids"`
}

func GetAgentTools(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	direct, err := q.ListDirectToolsForAgent(ctx, agentID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	groups, err := q.ListAgentToolGroups(ctx, agentID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	effective, err := q.ListEffectiveToolsForAgent(ctx, agentID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	groupIDs := make([]uuid.UUID, 0, len(groups))
	for _, g := range groups {
		groupIDs = append(groupIDs, g.ID)
	}
	directIDs := make([]uuid.UUID, 0, len(direct))
	for _, t := range direct {
		directIDs = append(directIDs, t.ID)
	}
	effIDs := make([]uuid.UUID, 0, len(effective))
	for _, t := range effective {
		effIDs = append(effIDs, t.ID)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"agentId":          agentID,
		"toolIds":          directIDs,
		"toolGroupIds":     groupIDs,
		"effectiveToolIds": effIDs,
		"tools":            toolsToResponses(r, effective),
		"groups":           groups,
	})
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
	if req.ToolIDs == nil {
		req.ToolIDs = []uuid.UUID{}
	}
	if req.ToolGroupIDs == nil {
		req.ToolGroupIDs = []uuid.UUID{}
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if err := q.ClearAgentTools(ctx, agentID); err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	if err := q.ClearAgentToolGroups(ctx, agentID); err != nil {
		httpx.WriteInternalError(w, "handlers/tools", err)
		return
	}
	for _, tid := range req.ToolIDs {
		_ = q.AddAgentTool(ctx, db.AddAgentToolParams{AgentID: agentID, ToolID: tid})
	}
	for _, gid := range req.ToolGroupIDs {
		_ = q.AddAgentToolGroup(ctx, db.AddAgentToolGroupParams{AgentID: agentID, GroupID: gid})
	}
	invalidateAgentToolSnap(agentID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"agent_id":       agentID,
		"tool_ids":       req.ToolIDs,
		"tool_group_ids": req.ToolGroupIDs,
	})
}

// prepareToolConfig seals web_search keys; other types pass through.
func prepareToolConfig(toolType string, cfg, existing []byte) ([]byte, error) {
	if strings.ToLower(strings.TrimSpace(toolType)) != "web_search" {
		return cfg, nil
	}
	return websearch.PrepareStore(cfg, existing)
}

// enforceMCPToolGate rejects MCP catalog tools whose mcp_tool_name is outside
// mcp_servers.config.allowed_tools (when that gate is set).
func enforceMCPToolGate(r *http.Request, toolType string, cfgJSON []byte) error {
	if strings.ToLower(strings.TrimSpace(toolType)) != "mcp" {
		return nil
	}
	var cfg tools.MCPToolConfig
	if err := json.Unmarshal(cfgJSON, &cfg); err != nil {
		return nil // create/update will fail elsewhere on bad config
	}
	if strings.TrimSpace(cfg.MCPServerName) == "" {
		return nil
	}
	toolName := strings.TrimSpace(cfg.MCPToolName)
	if toolName == "" {
		return nil
	}
	srv, err := db.New(db.Pool).GetMCPServerByName(r.Context(), cfg.MCPServerName)
	if err != nil {
		return fmt.Errorf("mcp server %q not found", cfg.MCPServerName)
	}
	if !tools.MCPToolAllowed(srv.Config, toolName) {
		return tools.ErrMCPToolGated(srv.Name, toolName)
	}
	return nil
}
