package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/rbac"
	"gratia/internal/toolgroups"
	"gratia/internal/tools"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("tools.get", actionGetTool)
	register("tools.create", actionCreateTool)
	register("tools.update", actionUpdateTool)
	register("tools.delete", actionDeleteTool)
	register("agents.list_tools", actionListAgentTools)
	register("agents.bind_tool", actionBindAgentTool)
	register("agents.unbind_tool", actionUnbindAgentTool)
	register("agents.set_tools", actionSetAgentTools)
	register("platform.actions", actionListPlatformActions)
}

func requireAdmin(ctx context.Context, queries *db.Queries) error {
	uid, err := auth.CurrentUserID(ctx)
	if err != nil {
		return fmt.Errorf("admin required: not authenticated")
	}
	id, err := uuid.Parse(uid)
	if err != nil {
		return fmt.Errorf("admin required: invalid user")
	}
	user, err := queries.GetUserByID(ctx, id)
	if err != nil || !user.Enabled {
		return fmt.Errorf("admin required: user not found")
	}
	svc := rbac.New(queries)
	ok, err := svc.HasPermission(ctx, id, rbac.PermUIAdminAccess)
	if err != nil || !ok {
		return fmt.Errorf("admin required")
	}
	return nil
}

func requirePerm(ctx context.Context, queries *db.Queries, code string) error {
	uid, err := auth.CurrentUserID(ctx)
	if err != nil {
		return fmt.Errorf("%s required: not authenticated", code)
	}
	id, err := uuid.Parse(uid)
	if err != nil {
		return fmt.Errorf("%s required: invalid user", code)
	}
	user, err := queries.GetUserByID(ctx, id)
	if err != nil || !user.Enabled {
		return fmt.Errorf("%s required: user not found", code)
	}
	svc := rbac.New(queries)
	ok, err := svc.HasPermission(ctx, id, code)
	if err != nil || !ok {
		return fmt.Errorf("%s required", code)
	}
	return nil
}

func requireConfirm(v bool, what string) error {
	if !v {
		return fmt.Errorf("%s requires confirm=true", what)
	}
	return nil
}

func actionListPlatformActions(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	actions, err := KnownActionsForUser(ctx, queries)
	if err != nil {
		return "", err
	}
	return encodeJSON(map[string]interface{}{
		"count":   len(actions),
		"actions": actions,
	})
}

func actionGetTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	tool, err := resolveTool(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	return encodeJSON(toolSummary(tool, true))
}

func actionCreateTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name        string          `json:"name"`
		ToolType    string          `json:"tool_type"`
		Description string          `json:"description"`
		Enabled     *bool           `json:"enabled"`
		Config      json.RawMessage `json:"config"`
		Confirm     bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "tools.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	toolType := strings.TrimSpace(params.ToolType)
	if name == "" || toolType == "" {
		return "", fmt.Errorf("name and tool_type are required")
	}
	cfg, err := validateToolConfig(toolType, params.Config)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(toolType, "mcp") {
		var mc tools.MCPToolConfig
		_ = json.Unmarshal(cfg, &mc)
		if strings.TrimSpace(mc.MCPServerName) != "" && strings.TrimSpace(mc.MCPToolName) != "" {
			srv, gerr := queries.GetMCPServerByName(ctx, mc.MCPServerName)
			if gerr != nil {
				return "", fmt.Errorf("mcp server %q not found", mc.MCPServerName)
			}
			if !tools.MCPToolAllowed(srv.Config, mc.MCPToolName) {
				return "", tools.ErrMCPToolGated(srv.Name, mc.MCPToolName)
			}
		}
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	groupID := toolgroups.UngroupedID
	if gid, ok := toolgroups.PlatformGroupForName(name); ok {
		groupID = gid
	}
	tool, err := queries.CreateTool(ctx, db.CreateToolParams{
		Name:        name,
		ToolType:    toolType,
		Description: pgtype.Text{String: params.Description, Valid: params.Description != ""},
		Config:      cfg,
		Enabled:     enabled,
		GroupID:     groupID,
		Tags:        []string{},
	})
	if err != nil {
		return "", fmt.Errorf("create tool: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "create",
		ResourceType: "tool",
		ResourceID:   tool.ID.String(),
		ResourceName: tool.Name,
		Summary:      "created tool via platform assistant",
		Detail:       map[string]interface{}{"toolType": tool.ToolType},
	})
	return encodeJSON(map[string]interface{}{
		"created": true,
		"tool":    toolSummary(tool, true),
	})
}

func actionUpdateTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID          string          `json:"id"`
		Name        string          `json:"name"`
		NewName     string          `json:"new_name"`
		ToolType    string          `json:"tool_type"`
		Description *string         `json:"description"`
		Enabled     *bool           `json:"enabled"`
		Config      json.RawMessage `json:"config"`
		Confirm     bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "tools.update"); err != nil {
		return "", err
	}
	existing, err := resolveTool(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	newName := existing.Name
	if n := strings.TrimSpace(params.NewName); n != "" {
		newName = n
	}
	toolType := existing.ToolType
	if t := strings.TrimSpace(params.ToolType); t != "" {
		toolType = t
	}
	desc := existing.Description
	if params.Description != nil {
		desc = pgtype.Text{String: *params.Description, Valid: *params.Description != ""}
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	cfg := existing.Config
	if len(params.Config) > 0 && string(params.Config) != "null" {
		cfg, err = validateToolConfig(toolType, params.Config)
		if err != nil {
			return "", err
		}
	} else if toolType != existing.ToolType {
		cfg, err = validateToolConfig(toolType, existing.Config)
		if err != nil {
			return "", err
		}
	}
	groupID := existing.GroupID
	tags := existing.Tags
	if tags == nil {
		tags = []string{}
	}
	if gid, ok := toolgroups.PlatformGroupForName(newName); ok {
		groupID = gid
	} else if _, was := toolgroups.PlatformGroupForName(existing.Name); was && !strings.HasPrefix(newName, "gm_") {
		groupID = toolgroups.UngroupedID
	}
	tool, err := queries.UpdateTool(ctx, db.UpdateToolParams{
		ID:          existing.ID,
		Name:        newName,
		ToolType:    toolType,
		Description: desc,
		Config:      cfg,
		Enabled:     enabled,
		GroupID:     groupID,
		Tags:        tags,
	})
	if err != nil {
		return "", fmt.Errorf("update tool: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "update",
		ResourceType: "tool",
		ResourceID:   tool.ID.String(),
		ResourceName: tool.Name,
		Summary:      "updated tool via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"updated": true,
		"tool":    toolSummary(tool, true),
	})
}

func actionDeleteTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Force   bool   `json:"force"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "tools.delete"); err != nil {
		return "", err
	}
	tool, err := resolveTool(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(tool.Name, "gm_") && !params.Force {
		return "", fmt.Errorf("refusing to delete system tool %q without force=true", tool.Name)
	}
	if err := queries.DeleteTool(ctx, tool.ID); err != nil {
		return "", fmt.Errorf("delete tool: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "delete",
		ResourceType: "tool",
		ResourceID:   tool.ID.String(),
		ResourceName: tool.Name,
		Summary:      "deleted tool via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"deleted": true,
		"id":      tool.ID.String(),
		"name":    tool.Name,
	})
}

func actionListAgentTools(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		AgentID        string `json:"agent_id"`
		AgentIndicator string `json:"agent_indicator"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	agent, err := resolveAgent(ctx, queries, params.AgentID, params.AgentIndicator)
	if err != nil {
		return "", err
	}
	rows, err := queries.ListEffectiveToolsForAgent(ctx, agent.ID)
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, t := range rows {
		items = append(items, toolSummary(t, false))
	}
	return encodeJSON(map[string]interface{}{
		"agentId":        agent.ID.String(),
		"agentIndicator": agent.Indicator,
		"count":          len(items),
		"tools":          items,
	})
}

func actionBindAgentTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		AgentID        string `json:"agent_id"`
		AgentIndicator string `json:"agent_indicator"`
		ToolID         string `json:"tool_id"`
		ToolName       string `json:"tool_name"`
		Confirm        bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.bind_tool"); err != nil {
		return "", err
	}
	agent, err := resolveAgent(ctx, queries, params.AgentID, params.AgentIndicator)
	if err != nil {
		return "", err
	}
	tool, err := resolveTool(ctx, queries, params.ToolID, params.ToolName)
	if err != nil {
		return "", err
	}
	if err := queries.AddAgentTool(ctx, db.AddAgentToolParams{AgentID: agent.ID, ToolID: tool.ID}); err != nil {
		return "", fmt.Errorf("bind tool: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "bind_tool",
		ResourceType: "agent",
		ResourceID:   agent.ID.String(),
		ResourceName: agent.Indicator,
		Summary:      "bound tool " + tool.Name,
		Detail:       map[string]interface{}{"toolName": tool.Name, "toolId": tool.ID.String()},
	})
	return encodeJSON(map[string]interface{}{
		"bound":          true,
		"agentIndicator": agent.Indicator,
		"toolName":       tool.Name,
	})
}

func actionUnbindAgentTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		AgentID        string `json:"agent_id"`
		AgentIndicator string `json:"agent_indicator"`
		ToolID         string `json:"tool_id"`
		ToolName       string `json:"tool_name"`
		Confirm        bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.unbind_tool"); err != nil {
		return "", err
	}
	agent, err := resolveAgent(ctx, queries, params.AgentID, params.AgentIndicator)
	if err != nil {
		return "", err
	}
	tool, err := resolveTool(ctx, queries, params.ToolID, params.ToolName)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteAgentTool(ctx, db.DeleteAgentToolParams{AgentID: agent.ID, ToolID: tool.ID}); err != nil {
		return "", fmt.Errorf("unbind tool: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "unbind_tool",
		ResourceType: "agent",
		ResourceID:   agent.ID.String(),
		ResourceName: agent.Indicator,
		Summary:      "unbound tool " + tool.Name,
		Detail:       map[string]interface{}{"toolName": tool.Name},
	})
	return encodeJSON(map[string]interface{}{
		"unbound":        true,
		"agentIndicator": agent.Indicator,
		"toolName":       tool.Name,
	})
}

func actionSetAgentTools(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		AgentID        string   `json:"agent_id"`
		AgentIndicator string   `json:"agent_indicator"`
		ToolNames      []string `json:"tool_names"`
		ToolIDs        []string `json:"tool_ids"`
		Confirm        bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.set_tools"); err != nil {
		return "", err
	}
	agent, err := resolveAgent(ctx, queries, params.AgentID, params.AgentIndicator)
	if err != nil {
		return "", err
	}
	ids := make([]uuid.UUID, 0, len(params.ToolNames)+len(params.ToolIDs))
	seen := map[uuid.UUID]struct{}{}
	for _, raw := range params.ToolIDs {
		id, perr := uuid.Parse(strings.TrimSpace(raw))
		if perr != nil {
			return "", fmt.Errorf("invalid tool_id %q", raw)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, name := range params.ToolNames {
		tool, rerr := resolveTool(ctx, queries, "", strings.TrimSpace(name))
		if rerr != nil {
			return "", rerr
		}
		if _, ok := seen[tool.ID]; ok {
			continue
		}
		seen[tool.ID] = struct{}{}
		ids = append(ids, tool.ID)
	}
	if err := queries.ClearAgentTools(ctx, agent.ID); err != nil {
		return "", fmt.Errorf("clear agent tools: %w", err)
	}
	bound := make([]string, 0, len(ids))
	for _, tid := range ids {
		if err := queries.AddAgentTool(ctx, db.AddAgentToolParams{AgentID: agent.ID, ToolID: tid}); err != nil {
			return "", fmt.Errorf("bind tool %s: %w", tid, err)
		}
		t, gerr := queries.GetToolByID(ctx, tid)
		if gerr == nil {
			bound = append(bound, t.Name)
		} else {
			bound = append(bound, tid.String())
		}
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "set_tools",
		ResourceType: "agent",
		ResourceID:   agent.ID.String(),
		ResourceName: agent.Indicator,
		Summary:      fmt.Sprintf("replaced agent tools (%d)", len(bound)),
		Detail:       map[string]interface{}{"tools": bound},
	})
	return encodeJSON(map[string]interface{}{
		"replaced":       true,
		"agentIndicator": agent.Indicator,
		"count":          len(bound),
		"tools":          bound,
	})
}

func validateToolConfig(toolType string, raw json.RawMessage) ([]byte, error) {
	toolType = strings.TrimSpace(toolType)
	switch toolType {
	case "mcp", "platform", "api", "sql", "rag":
	default:
		return nil, fmt.Errorf("unsupported tool_type %q (use mcp|platform|api|sql|rag)", toolType)
	}
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("invalid config JSON: %w", err)
	}
	switch toolType {
	case "mcp":
		server, _ := cfg["mcp_server_name"].(string)
		mcpTool, _ := cfg["mcp_tool_name"].(string)
		if strings.TrimSpace(server) == "" || strings.TrimSpace(mcpTool) == "" {
			return nil, fmt.Errorf("mcp tools require config.mcp_server_name and config.mcp_tool_name")
		}
	case "platform":
		action, _ := cfg["action"].(string)
		action = strings.TrimSpace(action)
		if action == "" {
			return nil, fmt.Errorf("platform tools require config.action")
		}
		if !HasAction(action) {
			return nil, fmt.Errorf("unknown platform action %q; use platform.actions to list", action)
		}
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func resolveTool(ctx context.Context, queries *db.Queries, idStr, name string) (db.GratiaTool, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return db.GratiaTool{}, fmt.Errorf("invalid tool id")
		}
		tool, err := queries.GetToolByID(ctx, id)
		if err != nil {
			return db.GratiaTool{}, fmt.Errorf("tool not found")
		}
		return tool, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return db.GratiaTool{}, fmt.Errorf("provide id or name")
	}
	rows, err := queries.ListTools(ctx)
	if err != nil {
		return db.GratiaTool{}, err
	}
	for _, t := range rows {
		if t.Name == name {
			return t, nil
		}
	}
	return db.GratiaTool{}, fmt.Errorf("tool not found: %s", name)
}

func resolveAgent(ctx context.Context, queries *db.Queries, idStr, indicatorOrName string) (db.GratiaAgent, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return db.GratiaAgent{}, fmt.Errorf("invalid agent id")
		}
		agent, err := queries.GetAgentByID(ctx, id)
		if err != nil {
			return db.GratiaAgent{}, fmt.Errorf("agent not found")
		}
		return agent, nil
	}
	key := strings.TrimSpace(indicatorOrName)
	if key == "" {
		return db.GratiaAgent{}, fmt.Errorf("provide agent_id, agent_indicator, or name")
	}
	if agent, err := queries.GetAgentByIndicator(ctx, key); err == nil {
		return agent, nil
	}
	rows, err := queries.ListAgents(ctx, db.ListAgentsParams{Limit: 500, Offset: 0})
	if err != nil {
		return db.GratiaAgent{}, err
	}
	lower := strings.ToLower(key)
	var byName []db.GratiaAgent
	for _, a := range rows {
		if strings.EqualFold(a.Indicator, key) {
			return a, nil
		}
		if strings.EqualFold(a.Name, key) {
			byName = append(byName, a)
		}
	}
	if len(byName) == 1 {
		return byName[0], nil
	}
	if len(byName) > 1 {
		inds := make([]string, 0, len(byName))
		for _, a := range byName {
			inds = append(inds, a.Indicator)
		}
		return db.GratiaAgent{}, fmt.Errorf("ambiguous name %q matches indicators %v; pass id or indicator", key, inds)
	}
	// Substring match on name as last resort (UI display names).
	var partial []db.GratiaAgent
	for _, a := range rows {
		if strings.Contains(strings.ToLower(a.Name), lower) {
			partial = append(partial, a)
		}
	}
	if len(partial) == 1 {
		return partial[0], nil
	}
	if len(partial) > 1 {
		inds := make([]string, 0, len(partial))
		for _, a := range partial {
			inds = append(inds, a.Indicator)
		}
		return db.GratiaAgent{}, fmt.Errorf("ambiguous name %q matches indicators %v; pass id or indicator", key, inds)
	}
	return db.GratiaAgent{}, fmt.Errorf("agent not found")
}

func toolSummary(t db.GratiaTool, withConfig bool) map[string]interface{} {
	out := map[string]interface{}{
		"id":       t.ID.String(),
		"name":     t.Name,
		"toolType": t.ToolType,
		"enabled":  t.Enabled,
		"groupId":  t.GroupID.String(),
	}
	if t.Description.Valid && t.Description.String != "" {
		out["description"] = t.Description.String
	}
	if len(t.Tags) > 0 {
		out["tags"] = t.Tags
	} else {
		out["tags"] = []string{}
	}
	if withConfig && len(t.Config) > 0 {
		var cfg interface{}
		if json.Unmarshal(t.Config, &cfg) == nil {
			out["config"] = cfg
		}
	}
	if t.UpdatedAt.Valid {
		out["updatedAt"] = t.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}
