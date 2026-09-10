package platform

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("tool_invocations.list", actionListToolInvocations)
	register("usage.list", actionListUsage)
	register("usage.top_llms", actionUsageTopLLMs)
}

func actionListToolInvocations(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit          int    `json:"limit"`
		ToolName       string `json:"tool_name"`
		ToolType       string `json:"tool_type"`
		AgentIndicator string `json:"agent_indicator"`
		OkOnly         *bool  `json:"ok_only"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	limit := clampLimit(params.Limit)
	// Fetch a wider window when filtering client-side.
	fetch := limit
	if params.ToolName != "" || params.ToolType != "" || params.AgentIndicator != "" || params.OkOnly != nil {
		fetch = clampLimit(int(limit) * 3)
		if fetch < 50 {
			fetch = 50
		}
	}
	rows, err := queries.ListToolInvocations(ctx, fetch)
	if err != nil {
		return "", err
	}
	wantName := strings.TrimSpace(params.ToolName)
	wantType := strings.TrimSpace(params.ToolType)
	wantAgent := strings.TrimSpace(params.AgentIndicator)
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		if wantName != "" && r.ToolName != wantName {
			continue
		}
		if wantType != "" && r.ToolType != wantType {
			continue
		}
		if wantAgent != "" && (!r.AgentIndicator.Valid || r.AgentIndicator.String != wantAgent) {
			continue
		}
		if params.OkOnly != nil && r.Ok != *params.OkOnly {
			continue
		}
		item := map[string]interface{}{
			"id":        r.ID.String(),
			"toolName":  r.ToolName,
			"toolType":  r.ToolType,
			"ok":        r.Ok,
			"latencyMs": r.LatencyMs,
		}
		if r.AgentIndicator.Valid {
			item["agentIndicator"] = r.AgentIndicator.String
		}
		if r.AgentName.Valid {
			item["agentName"] = r.AgentName.String
		}
		if r.MCPServer.Valid && r.MCPServer.String != "" {
			item["mcpServer"] = r.MCPServer.String
		}
		if r.MCPTool.Valid && r.MCPTool.String != "" {
			item["mcpTool"] = r.MCPTool.String
		}
		if r.ErrorMessage.Valid && r.ErrorMessage.String != "" {
			item["errorMessage"] = truncate(r.ErrorMessage.String, 300)
		}
		if r.ResultText.Valid && r.ResultText.String != "" {
			item["resultPreview"] = truncate(r.ResultText.String, 400)
		}
		if r.CreatedAt.Valid {
			item["createdAt"] = r.CreatedAt.Time.UTC().Format(time.RFC3339)
		}
		items = append(items, item)
		if len(items) >= int(limit) {
			break
		}
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "invocations": items})
}

func actionListUsage(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	rows, err := queries.ListRecentUsageLog(ctx, clampLimit(params.Limit))
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		item := map[string]interface{}{
			"id":        r.ID.String(),
			"model":     r.Model,
			"operation": r.Operation,
			"tokensIn":  r.TokensIn,
			"tokensOut": r.TokensOut,
			"source":    r.Source,
			"userEmail": r.UserEmail,
			"userName":  r.UserName,
		}
		if r.LLMID.Valid {
			item["llmId"] = r.LLMID.UUID.String()
		}
		if r.AgentID.Valid {
			item["agentId"] = r.AgentID.UUID.String()
		}
		if r.LatencyMs.Valid {
			item["latencyMs"] = r.LatencyMs.Int32
		}
		if r.CreatedAt.Valid {
			item["createdAt"] = r.CreatedAt.Time.UTC().Format(time.RFC3339)
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "usage": items})
}

func actionUsageTopLLMs(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit int `json:"limit"`
		Days  int `json:"days"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	days := params.Days
	if days <= 0 {
		days = 7
	}
	if days > 90 {
		days = 90
	}
	since := time.Now().UTC().AddDate(0, 0, -days)
	limit := clampLimit(params.Limit)
	if limit > 20 {
		limit = 20
	}
	rows, err := queries.TopLLMsByUsageSince(ctx, db.TopLLMsByUsageSinceParams{
		CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
		Limit:     limit,
	})
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		items = append(items, map[string]interface{}{
			"llmId":         r.LLMID.String(),
			"llmName":       r.LLMName,
			"provider":      r.Provider,
			"totalRequests": r.TotalRequests,
			"tokensTotal":   r.TokensTotal,
		})
	}
	return encodeJSON(map[string]interface{}{
		"since":   since.Format(time.RFC3339),
		"days":    days,
		"count":   len(items),
		"topLlms": items,
	})
}
