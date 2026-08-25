package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/toolgroups"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var slugRE = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func init() {
	register("tool_groups.list", actionListToolGroups)
	register("tool_groups.get", actionGetToolGroup)
	register("tool_groups.create", actionCreateToolGroup)
	register("tool_groups.update", actionUpdateToolGroup)
	register("tool_groups.delete", actionDeleteToolGroup)
	register("tools.set_group", actionSetToolGroup)
	register("agents.list_tool_groups", actionListAgentToolGroups)
	register("agents.bind_tool_group", actionBindAgentToolGroup)
	register("agents.unbind_tool_group", actionUnbindAgentToolGroup)
	register("agents.set_tool_groups", actionSetAgentToolGroups)
}

func actionListToolGroups(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	rows, err := queries.ListToolGroups(ctx)
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, g := range rows {
		c, _ := queries.CountToolsInGroup(ctx, g.ID)
		items = append(items, toolGroupSummary(g, c))
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "groups": items})
}

func actionGetToolGroup(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Slug string `json:"slug"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	g, err := resolveToolGroup(ctx, queries, params.ID, params.Slug)
	if err != nil {
		return "", err
	}
	c, _ := queries.CountToolsInGroup(ctx, g.ID)
	tools, _ := queries.ListToolsByGroup(ctx, g.ID)
	toolNames := make([]string, 0, len(tools))
	for _, t := range tools {
		toolNames = append(toolNames, t.Name)
	}
	out := toolGroupSummary(g, c)
	out["tools"] = toolNames
	return encodeJSON(out)
}

func actionCreateToolGroup(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Description string `json:"description"`
		Confirm     bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "tool_groups.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	slug := strings.TrimSpace(params.Slug)
	if slug == "" {
		slug = slugify(name)
	}
	if !slugRE.MatchString(slug) {
		return "", fmt.Errorf("invalid slug (use lowercase kebab-case)")
	}
	g, err := queries.CreateToolGroup(ctx, db.CreateToolGroupParams{
		Name:        name,
		Slug:        slug,
		Description: pgtype.Text{String: strings.TrimSpace(params.Description), Valid: strings.TrimSpace(params.Description) != ""},
	})
	if err != nil {
		return "", fmt.Errorf("create tool group: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "tool_group",
		ResourceID: g.ID.String(), ResourceName: g.Slug,
		Summary: "created tool group via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"created": true, "group": toolGroupSummary(g, 0)})
}

func actionUpdateToolGroup(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID          string  `json:"id"`
		Slug        string  `json:"slug"`
		Name        string  `json:"name"`
		Description *string `json:"description"`
		Confirm     bool    `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "tool_groups.update"); err != nil {
		return "", err
	}
	existing, err := resolveToolGroup(ctx, queries, params.ID, params.Slug)
	if err != nil {
		return "", err
	}
	if existing.IsSystem {
		return "", fmt.Errorf("system tool groups cannot be renamed")
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		name = existing.Name
	}
	desc := existing.Description
	if params.Description != nil {
		d := strings.TrimSpace(*params.Description)
		desc = pgtype.Text{String: d, Valid: d != ""}
	}
	g, err := queries.UpdateToolGroup(ctx, db.UpdateToolGroupParams{
		ID: existing.ID, Name: name, Description: desc,
	})
	if err != nil {
		return "", fmt.Errorf("update tool group: %w", err)
	}
	c, _ := queries.CountToolsInGroup(ctx, g.ID)
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "tool_group",
		ResourceID: g.ID.String(), ResourceName: g.Slug,
		Summary: "updated tool group via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "group": toolGroupSummary(g, c)})
}

func actionDeleteToolGroup(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Slug    string `json:"slug"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "tool_groups.delete"); err != nil {
		return "", err
	}
	existing, err := resolveToolGroup(ctx, queries, params.ID, params.Slug)
	if err != nil {
		return "", err
	}
	if existing.IsSystem {
		return "", fmt.Errorf("system tool groups cannot be deleted")
	}
	tools, _ := queries.ListToolsByGroup(ctx, existing.ID)
	for _, t := range tools {
		tags := t.Tags
		if tags == nil {
			tags = []string{}
		}
		_, _ = queries.UpdateTool(ctx, db.UpdateToolParams{
			ID: t.ID, Name: t.Name, ToolType: t.ToolType, Description: t.Description,
			Config: t.Config, Enabled: t.Enabled, GroupID: toolgroups.UngroupedID, Tags: tags,
		})
	}
	n, err := queries.DeleteToolGroup(ctx, existing.ID)
	if err != nil {
		return "", fmt.Errorf("delete tool group: %w", err)
	}
	if n == 0 {
		return "", fmt.Errorf("system tool groups cannot be deleted")
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "tool_group",
		ResourceID: existing.ID.String(), ResourceName: existing.Slug,
		Summary: "deleted tool group via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"deleted": true, "id": existing.ID.String(), "slug": existing.Slug,
		"movedToUngrouped": len(tools),
	})
}

func actionSetToolGroup(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ToolID      string `json:"tool_id"`
		ToolName    string `json:"tool_name"`
		GroupID     string `json:"group_id"`
		GroupSlug   string `json:"group_slug"`
		Confirm     bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "tools.set_group"); err != nil {
		return "", err
	}
	tool, err := resolveTool(ctx, queries, params.ToolID, params.ToolName)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(tool.Name, "gm_") {
		return "", fmt.Errorf("cannot move system gm_* tools between groups (seed-managed)")
	}
	group, err := resolveToolGroup(ctx, queries, params.GroupID, params.GroupSlug)
	if err != nil {
		return "", err
	}
	if group.IsSystem && group.Slug != "ungrouped" {
		return "", fmt.Errorf("cannot assign tools to locked system group %s", group.Slug)
	}
	tags := tool.Tags
	if tags == nil {
		tags = []string{}
	}
	updated, err := queries.UpdateTool(ctx, db.UpdateToolParams{
		ID: tool.ID, Name: tool.Name, ToolType: tool.ToolType, Description: tool.Description,
		Config: tool.Config, Enabled: tool.Enabled, GroupID: group.ID, Tags: tags,
	})
	if err != nil {
		return "", fmt.Errorf("set tool group: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "set_group", ResourceType: "tool",
		ResourceID: tool.ID.String(), ResourceName: tool.Name,
		Summary: "moved tool to group " + group.Slug,
		Detail:  map[string]interface{}{"groupSlug": group.Slug},
	})
	return encodeJSON(map[string]interface{}{
		"updated": true, "tool": toolSummary(updated, false), "groupSlug": group.Slug,
	})
}

func actionListAgentToolGroups(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	rows, err := queries.ListAgentToolGroups(ctx, agent.ID)
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, g := range rows {
		c, _ := queries.CountToolsInGroup(ctx, g.ID)
		items = append(items, toolGroupSummary(g, c))
	}
	return encodeJSON(map[string]interface{}{
		"agentId": agent.ID.String(), "agentIndicator": agent.Indicator,
		"count": len(items), "groups": items,
	})
}

func actionBindAgentToolGroup(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		AgentID        string `json:"agent_id"`
		AgentIndicator string `json:"agent_indicator"`
		GroupID        string `json:"group_id"`
		GroupSlug      string `json:"group_slug"`
		Confirm        bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.bind_tool_group"); err != nil {
		return "", err
	}
	agent, err := resolveAgent(ctx, queries, params.AgentID, params.AgentIndicator)
	if err != nil {
		return "", err
	}
	group, err := resolveToolGroup(ctx, queries, params.GroupID, params.GroupSlug)
	if err != nil {
		return "", err
	}
	if err := queries.AddAgentToolGroup(ctx, db.AddAgentToolGroupParams{AgentID: agent.ID, GroupID: group.ID}); err != nil {
		return "", fmt.Errorf("bind tool group: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "bind_tool_group", ResourceType: "agent",
		ResourceID: agent.ID.String(), ResourceName: agent.Indicator,
		Summary: "bound tool group " + group.Slug,
	})
	return encodeJSON(map[string]interface{}{
		"bound": true, "agentIndicator": agent.Indicator, "groupSlug": group.Slug,
	})
}

func actionUnbindAgentToolGroup(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		AgentID        string `json:"agent_id"`
		AgentIndicator string `json:"agent_indicator"`
		GroupID        string `json:"group_id"`
		GroupSlug      string `json:"group_slug"`
		Confirm        bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.unbind_tool_group"); err != nil {
		return "", err
	}
	agent, err := resolveAgent(ctx, queries, params.AgentID, params.AgentIndicator)
	if err != nil {
		return "", err
	}
	group, err := resolveToolGroup(ctx, queries, params.GroupID, params.GroupSlug)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteAgentToolGroup(ctx, db.DeleteAgentToolGroupParams{AgentID: agent.ID, GroupID: group.ID}); err != nil {
		return "", fmt.Errorf("unbind tool group: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "unbind_tool_group", ResourceType: "agent",
		ResourceID: agent.ID.String(), ResourceName: agent.Indicator,
		Summary: "unbound tool group " + group.Slug,
	})
	return encodeJSON(map[string]interface{}{
		"unbound": true, "agentIndicator": agent.Indicator, "groupSlug": group.Slug,
	})
}

func actionSetAgentToolGroups(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		AgentID        string   `json:"agent_id"`
		AgentIndicator string   `json:"agent_indicator"`
		GroupSlugs     []string `json:"group_slugs"`
		GroupIDs       []string `json:"group_ids"`
		Confirm        bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.set_tool_groups"); err != nil {
		return "", err
	}
	agent, err := resolveAgent(ctx, queries, params.AgentID, params.AgentIndicator)
	if err != nil {
		return "", err
	}
	ids := make([]uuid.UUID, 0, len(params.GroupSlugs)+len(params.GroupIDs))
	seen := map[uuid.UUID]struct{}{}
	for _, raw := range params.GroupIDs {
		g, rerr := resolveToolGroup(ctx, queries, strings.TrimSpace(raw), "")
		if rerr != nil {
			return "", rerr
		}
		if _, ok := seen[g.ID]; ok {
			continue
		}
		seen[g.ID] = struct{}{}
		ids = append(ids, g.ID)
	}
	for _, slug := range params.GroupSlugs {
		g, rerr := resolveToolGroup(ctx, queries, "", strings.TrimSpace(slug))
		if rerr != nil {
			return "", rerr
		}
		if _, ok := seen[g.ID]; ok {
			continue
		}
		seen[g.ID] = struct{}{}
		ids = append(ids, g.ID)
	}
	if err := queries.ClearAgentToolGroups(ctx, agent.ID); err != nil {
		return "", fmt.Errorf("clear agent tool groups: %w", err)
	}
	slugs := make([]string, 0, len(ids))
	for _, gid := range ids {
		if err := queries.AddAgentToolGroup(ctx, db.AddAgentToolGroupParams{AgentID: agent.ID, GroupID: gid}); err != nil {
			return "", fmt.Errorf("bind tool group: %w", err)
		}
		if g, gerr := queries.GetToolGroupByID(ctx, gid); gerr == nil {
			slugs = append(slugs, g.Slug)
		}
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "set_tool_groups", ResourceType: "agent",
		ResourceID: agent.ID.String(), ResourceName: agent.Indicator,
		Summary: fmt.Sprintf("replaced agent tool groups (%d)", len(slugs)),
		Detail:  map[string]interface{}{"groups": slugs},
	})
	return encodeJSON(map[string]interface{}{
		"replaced": true, "agentIndicator": agent.Indicator, "count": len(slugs), "groups": slugs,
	})
}

func resolveToolGroup(ctx context.Context, queries *db.Queries, idStr, slug string) (db.GratiaToolGroup, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return db.GratiaToolGroup{}, fmt.Errorf("invalid group id")
		}
		g, err := queries.GetToolGroupByID(ctx, id)
		if err != nil {
			return db.GratiaToolGroup{}, fmt.Errorf("tool group not found")
		}
		return g, nil
	}
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return db.GratiaToolGroup{}, fmt.Errorf("provide id or slug")
	}
	g, err := queries.GetToolGroupBySlug(ctx, slug)
	if err != nil {
		return db.GratiaToolGroup{}, fmt.Errorf("tool group not found")
	}
	return g, nil
}

func toolGroupSummary(g db.GratiaToolGroup, count int64) map[string]interface{} {
	out := map[string]interface{}{
		"id": g.ID.String(), "name": g.Name, "slug": g.Slug,
		"isSystem": g.IsSystem, "toolCount": count,
	}
	if g.Description.Valid && g.Description.String != "" {
		out["description"] = g.Description.String
	}
	return out
}

func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, " ", "-")
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	for strings.Contains(out, "--") {
		out = strings.ReplaceAll(out, "--", "-")
	}
	return strings.Trim(out, "-")
}
