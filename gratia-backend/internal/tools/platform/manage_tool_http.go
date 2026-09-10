package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func init() {
	register("tools.http.list", actionListToolHTTPEndpoints)
	register("tools.http.get", actionGetToolHTTP)
	register("tools.http.update", actionUpdateToolHTTP)
}

func actionListToolHTTPEndpoints(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		EnabledOnly bool `json:"enabled_only"`
		Limit       int  `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	rows, err := queries.ListToolHTTPEndpointSummaries(ctx)
	if err != nil {
		return "", err
	}
	limit := clampLimit(params.Limit)
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if params.EnabledOnly && !row.Enabled {
			continue
		}
		item := map[string]any{
			"id":            row.ID.String(),
			"tool_id":       row.ToolID.String(),
			"enabled":       row.Enabled,
			"endpoint_path": "/api/v1/t/" + row.ID.String(),
		}
		if tool, err := queries.GetToolByID(ctx, row.ToolID); err == nil {
			item["tool_name"] = tool.Name
			item["tool_type"] = tool.ToolType
		}
		items = append(items, item)
		if len(items) >= int(limit) {
			break
		}
	}
	return encodeJSON(map[string]any{"count": len(items), "endpoints": items})
}

func actionGetToolHTTP(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ToolID     string `json:"tool_id"`
		ToolName   string `json:"tool_name"`
		EndpointID string `json:"endpoint_id"`
		ID         string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	epID := strings.TrimSpace(params.EndpointID)
	if epID == "" {
		epID = strings.TrimSpace(params.ID)
	}
	if epID != "" {
		id, err := uuid.Parse(epID)
		if err != nil {
			return "", fmt.Errorf("invalid endpoint id")
		}
		ep, err := queries.GetToolHTTPEndpointByID(ctx, id)
		if err != nil {
			return "", fmt.Errorf("endpoint not found")
		}
		tool, err := queries.GetToolByID(ctx, ep.ToolID)
		if err != nil {
			return "", fmt.Errorf("tool not found")
		}
		return encodeJSON(toolHTTPSummary(&ep, tool))
	}
	tool, err := resolveTool(ctx, queries, params.ToolID, params.ToolName)
	if err != nil {
		return "", err
	}
	ep, err := queries.GetToolHTTPEndpointByToolID(ctx, tool.ID)
	if err != nil {
		return encodeJSON(toolHTTPSummary(nil, tool))
	}
	return encodeJSON(toolHTTPSummary(&ep, tool))
}

func actionUpdateToolHTTP(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ToolID             string   `json:"tool_id"`
		ToolName           string   `json:"tool_name"`
		Enabled            *bool    `json:"enabled"`
		RateLimitPerMinute *int32   `json:"rate_limit_per_minute"`
		MaxBodyBytes       *int32   `json:"max_body_bytes"`
		TimeoutMs          *int32   `json:"timeout_ms"`
		IPAllowlist        []string `json:"ip_allowlist"`
		Confirm            bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "tools.http.update"); err != nil {
		return "", err
	}
	tool, err := resolveTool(ctx, queries, params.ToolID, params.ToolName)
	if err != nil {
		return "", err
	}
	if tool.ToolType != "mcp" {
		return "", fmt.Errorf("only mcp tools support HTTP access")
	}
	enabled := false
	rate := int32(60)
	maxBody := int32(65536)
	timeout := int32(30000)
	var allow []string
	if existing, err := queries.GetToolHTTPEndpointByToolID(ctx, tool.ID); err == nil {
		enabled = existing.Enabled
		rate = existing.RateLimitPerMinute
		maxBody = existing.MaxBodyBytes
		timeout = existing.TimeoutMs
		allow = existing.IPAllowlist
	}
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	if params.RateLimitPerMinute != nil && *params.RateLimitPerMinute > 0 {
		rate = *params.RateLimitPerMinute
	}
	if params.MaxBodyBytes != nil && *params.MaxBodyBytes > 0 {
		maxBody = *params.MaxBodyBytes
	}
	if params.TimeoutMs != nil {
		timeout = *params.TimeoutMs
		if timeout < 1000 {
			timeout = 1000
		}
		if timeout > 60000 {
			timeout = 60000
		}
	}
	if params.IPAllowlist != nil {
		allow = params.IPAllowlist
	}
	adminID, _ := currentUserUUID(ctx)
	ep, err := queries.UpsertToolHTTPEndpoint(ctx, db.UpsertToolHTTPEndpointParams{
		ToolID:             tool.ID,
		Enabled:            enabled,
		RateLimitPerMinute: rate,
		MaxBodyBytes:       maxBody,
		TimeoutMs:          timeout,
		IPAllowlist:        allow,
		CreatedBy:          uuid.NullUUID{UUID: adminID, Valid: adminID != uuid.Nil},
	})
	if err != nil {
		return "", fmt.Errorf("upsert tool http endpoint: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "tool_http_endpoint",
		ResourceID: ep.ID.String(), ResourceName: tool.Name,
		Summary: "tool http endpoint updated via platform assistant",
	})
	return encodeJSON(map[string]any{"updated": true, "endpoint": toolHTTPSummary(&ep, tool)})
}

func toolHTTPSummary(ep *db.GratiaToolHTTPEndpoint, tool db.GratiaTool) map[string]any {
	m := map[string]any{
		"tool_id":   tool.ID.String(),
		"tool_name": tool.Name,
		"tool_type": tool.ToolType,
		"enabled":   false,
	}
	if ep == nil {
		m["endpoint_path"] = ""
		m["rate_limit_per_minute"] = 60
		m["max_body_bytes"] = 65536
		m["timeout_ms"] = 30000
		m["ip_allowlist"] = []string{}
		return m
	}
	m["id"] = ep.ID.String()
	m["enabled"] = ep.Enabled
	m["endpoint_path"] = "/api/v1/t/" + ep.ID.String()
	m["rate_limit_per_minute"] = ep.RateLimitPerMinute
	m["max_body_bytes"] = ep.MaxBodyBytes
	m["timeout_ms"] = ep.TimeoutMs
	allow := ep.IPAllowlist
	if allow == nil {
		allow = []string{}
	}
	m["ip_allowlist"] = allow
	return m
}
