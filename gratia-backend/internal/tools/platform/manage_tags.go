package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
)

func init() {
	register("tags.list", actionListTags)
	register("tags.tools", actionListToolsByTag)
	register("tools.set_tags", actionSetToolTags)
}

func actionListTags(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Prefix string `json:"prefix"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	rows, err := queries.ListTools(ctx)
	if err != nil {
		return "", err
	}
	counts := map[string]int{}
	prefix := strings.ToLower(strings.TrimSpace(params.Prefix))
	for _, t := range rows {
		for _, tag := range t.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			if prefix != "" && !strings.HasPrefix(strings.ToLower(tag), prefix) {
				continue
			}
			counts[tag]++
		}
	}
	names := make([]string, 0, len(counts))
	for tag := range counts {
		names = append(names, tag)
	}
	sort.Strings(names)
	items := make([]map[string]interface{}, 0, len(names))
	for _, tag := range names {
		items = append(items, map[string]interface{}{"tag": tag, "toolCount": counts[tag]})
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "tags": items})
}

func actionListToolsByTag(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Tag   string `json:"tag"`
		Limit int    `json:"limit"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	want := strings.TrimSpace(params.Tag)
	if want == "" {
		return "", fmt.Errorf("tag is required")
	}
	rows, err := queries.ListTools(ctx)
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0)
	for _, t := range rows {
		if !toolHasTag(t.Tags, want) {
			continue
		}
		items = append(items, toolSummary(t, false))
	}
	limit := int(clampLimit(params.Limit))
	if len(items) > limit {
		items = items[:limit]
	}
	return encodeJSON(map[string]interface{}{"tag": want, "count": len(items), "tools": items})
}

func actionSetToolTags(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string   `json:"id"`
		Name    string   `json:"name"`
		Tags    []string `json:"tags"`
		Confirm bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "tools.set_tags"); err != nil {
		return "", err
	}
	tool, err := resolveTool(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	tags := normalizeTags(params.Tags)
	updated, err := queries.UpdateTool(ctx, db.UpdateToolParams{
		ID: tool.ID, Name: tool.Name, ToolType: tool.ToolType, Description: tool.Description,
		Config: tool.Config, Enabled: tool.Enabled, GroupID: tool.GroupID, Tags: tags,
	})
	if err != nil {
		return "", fmt.Errorf("set tags: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "set_tags", ResourceType: "tool",
		ResourceID: tool.ID.String(), ResourceName: tool.Name,
		Summary: fmt.Sprintf("set tags (%d)", len(tags)),
		Detail:  map[string]interface{}{"tags": tags},
	})
	return encodeJSON(map[string]interface{}{"updated": true, "tool": toolSummary(updated, false)})
}

func toolHasTag(tags []string, want string) bool {
	for _, t := range tags {
		if strings.EqualFold(strings.TrimSpace(t), want) {
			return true
		}
	}
	return false
}

func normalizeTags(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}
