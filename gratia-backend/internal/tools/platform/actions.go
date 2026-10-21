package platform

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"gratia/internal/agentmemory"
	"gratia/internal/build"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/storage"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("system.health", actionHealth)
	register("agents.list", actionListAgents)
	register("knowledge.list", actionListKnowledge)
	register("sandboxes.list", actionListSandboxes)
	register("jobs.list", actionListJobs)
	register("llms.list", actionListLLMs)
	register("tools.list", actionListTools)
	register("mcp.list", actionListMCP)
	register("users.list", actionListUsers)
	register("datasources.list", actionListDatasources)
}

func actionHealth(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	out := map[string]interface{}{
		"version": build.Version,
		"commit":  build.Commit,
	}
	status := "ok"

	if db.Pool == nil {
		out["db"] = "not_connected"
		status = "degraded"
	} else if err := db.Pool.Ping(ctx); err != nil {
		out["db"] = "unavailable"
		status = "degraded"
	} else {
		out["db"] = "ok"
	}

	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	st, detail, lat := storage.Probe(probeCtx)
	cancel()
	out["storage"] = st
	if st == "ok" && detail != "" {
		out["storage_detail"] = detail
	}
	if lat > 0 {
		out["storage_latency_ms"] = lat
	}
	if st == "unavailable" {
		status = "degraded"
	}

	bifrostStart := time.Now()
	bifrostReq, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, llmgateway.BifrostHTTPBase()+"/v1/models", nil)
	if reqErr != nil {
		out["bifrost"] = "error"
		status = "degraded"
	} else {
		bifrostCtx, bifrostCancel := context.WithTimeout(ctx, 5*time.Second)
		bifrostReq = bifrostReq.WithContext(bifrostCtx)
		bifrostResp, bifrostErr := http.DefaultClient.Do(bifrostReq)
		bifrostCancel()
		if bifrostErr != nil {
			out["bifrost"] = "error"
			status = "degraded"
		} else {
			bifrostResp.Body.Close()
			if bifrostResp.StatusCode >= 200 && bifrostResp.StatusCode < 300 {
				out["bifrost"] = "ok"
				out["bifrost_latency_ms"] = time.Since(bifrostStart).Milliseconds()
			} else {
				out["bifrost"] = "error"
				status = "degraded"
			}
		}
	}

	out["memory"] = memoryHealthStatus(ctx, queries)
	if out["memory"] == "unavailable" {
		status = "degraded"
	}
	out["worker"] = "not_checked"
	out["status"] = status
	return encodeJSON(out)
}

func memoryHealthStatus(ctx context.Context, queries *db.Queries) string {
	if queries == nil {
		return "unknown"
	}
	raw, err := queries.GetMemoryConfig(ctx)
	if err != nil {
		return "unknown"
	}
	cfg, err := agentmemory.ParseRuntimeConfig(raw)
	if err != nil {
		return "unknown"
	}
	if !cfg.Enabled {
		return "disabled"
	}
	base := strings.TrimSpace(cfg.BackendURL)
	if base == "" {
		return "unconfigured"
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, strings.TrimRight(base, "/"), nil)
	if err != nil {
		return "unavailable"
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "unavailable"
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return "unavailable"
	}
	return "ok"
}

func actionListAgents(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	rows, err := queries.ListAgents(ctx, db.ListAgentsParams{
		Limit:  clampLimit(params.Limit),
		Offset: 0,
	})
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, a := range rows {
		items = append(items, map[string]interface{}{
			"id":        a.ID.String(),
			"indicator": a.Indicator,
			"name":      a.Name,
			"agentType": a.AgentType,
			"enabled":   a.Enabled,
		})
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "agents": items})
}

func actionListKnowledge(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	rows, err := queries.ListKnowledge(ctx, db.ListKnowledgeParams{
		Limit:  clampLimit(params.Limit),
		Offset: 0,
	})
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, k := range rows {
		item := map[string]interface{}{
			"id":         k.ID.String(),
			"name":       k.Name,
			"sourceType": k.SourceType,
			"status":     k.Status,
		}
		if k.Description.Valid {
			item["description"] = k.Description.String
		}
		if k.SyncSchedule.Valid && k.SyncSchedule.String != "" {
			item["syncSchedule"] = k.SyncSchedule.String
		}
		if k.S3Bucket.Valid {
			item["s3Bucket"] = k.S3Bucket.String
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "knowledge": items})
}

func actionListSandboxes(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	_ = args
	rows, err := queries.ListSandboxes(ctx)
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, s := range rows {
		items = append(items, map[string]interface{}{
			"id":              s.ID.String(),
			"name":            s.Name,
			"runtimeLanguage": s.RuntimeLanguage,
			"status":          s.Status,
		})
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "sandboxes": items})
}

func actionListJobs(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Status string `json:"status"`
		Kind   string `json:"kind"`
		Limit  int    `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	status := params.Status
	if status == "" {
		status = "all"
	}
	rows, err := queries.ListBackgroundJobsAdmin(ctx, db.ListBackgroundJobsAdminParams{
		Status: textOrNull(status),
		Kind:   textOrNull(params.Kind),
		Search: textOrNull(""),
		Offset: 0,
		Limit:  clampLimit(params.Limit),
	})
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, j := range rows {
		item := map[string]interface{}{
			"id":       j.ID,
			"kind":     j.Kind,
			"status":   j.Status,
			"attempts": j.Attempts,
		}
		if j.LastError.Valid && j.LastError.String != "" {
			item["lastError"] = j.LastError.String
		}
		if j.CreatedAt.Valid {
			item["createdAt"] = j.CreatedAt.Time.UTC().Format(time.RFC3339)
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "jobs": items})
}

func actionListLLMs(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	rows, err := queries.ListLLMs(ctx)
	if err != nil {
		return "", err
	}
	limit := int(clampLimit(params.Limit))
	if len(rows) > limit {
		rows = rows[:limit]
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, l := range rows {
		item := map[string]interface{}{
			"id":        l.ID.String(),
			"name":      l.Name,
			"provider":  l.Provider,
			"modelName": l.ModelName,
			"enabled":   l.Enabled,
		}
		if l.BaseURL.Valid && l.BaseURL.String != "" {
			item["baseUrl"] = l.BaseURL.String
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "llms": items})
}

func actionListTools(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit    int    `json:"limit"`
		ToolType string `json:"tool_type"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	rows, err := queries.ListTools(ctx)
	if err != nil {
		return "", err
	}
	wantType := strings.TrimSpace(params.ToolType)
	items := make([]map[string]interface{}, 0, len(rows))
	for _, t := range rows {
		if wantType != "" && t.ToolType != wantType {
			continue
		}
		item := map[string]interface{}{
			"id":       t.ID.String(),
			"name":     t.Name,
			"toolType": t.ToolType,
			"enabled":  t.Enabled,
		}
		if t.Description.Valid && t.Description.String != "" {
			item["description"] = t.Description.String
		}
		items = append(items, item)
	}
	limit := int(clampLimit(params.Limit))
	if len(items) > limit {
		items = items[:limit]
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "tools": items})
}

func actionListMCP(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	_ = args
	rows, err := queries.ListMCPServers(ctx)
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, m := range rows {
		items = append(items, map[string]interface{}{
			"id":      m.ID.String(),
			"name":    m.Name,
			"url":     m.URL,
			"enabled": m.Enabled,
		})
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "mcpServers": items})
}

func actionListUsers(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	rows, err := queries.ListUsers(ctx, db.ListUsersParams{
		Limit:  clampLimit(params.Limit),
		Offset: 0,
	})
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, u := range rows {
		items = append(items, map[string]interface{}{
			"id":      u.ID.String(),
			"email":   u.Email,
			"name":    u.Name,
			"role":    u.Role,
			"enabled": u.Enabled,
		})
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "users": items})
}

func actionListDatasources(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	_ = args
	rows, err := queries.ListDatasources(ctx)
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, d := range rows {
		item := map[string]interface{}{
			"id":     d.ID.String(),
			"name":   d.Name,
			"kind":   d.Kind,
			"status": d.Status,
		}
		if d.LastProbeError.Valid && d.LastProbeError.String != "" {
			item["lastProbeError"] = d.LastProbeError.String
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "datasources": items})
}

func textOrNull(s string) pgtype.Text {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}
