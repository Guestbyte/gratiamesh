package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/httpx"
)

// DashboardStatsResponse representa los KPIs del dashboard.
type DashboardStatsResponse struct {
	Users           int64 `json:"users"`
	Agents          int64 `json:"agents"`
	LLMs            int64 `json:"llms"`
	Knowledge       int64 `json:"knowledge"`
	Datasources     int64 `json:"datasources"`
	Sessions        int64 `json:"sessions"`
	Messages        int64 `json:"messages"`
	FailedJobs      int64 `json:"failed_jobs"`
	ChatRequests24h int64 `json:"chat_requests_24h"`
	ChatTokens24h   int64 `json:"chat_tokens_24h"`
}

func DashboardStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	stats := DashboardStatsResponse{}

	if c, err := queries.CountUsers(ctx); err == nil {
		stats.Users = c
	}
	if c, err := queries.CountAgents(ctx); err == nil {
		stats.Agents = c
	}
	if c, err := queries.CountLLMs(ctx); err == nil {
		stats.LLMs = c
	}
	if c, err := queries.CountKnowledge(ctx); err == nil {
		stats.Knowledge = c
	}
	if c, err := queries.CountDatasources(ctx); err == nil {
		stats.Datasources = c
	}
	if c, err := queries.CountChatSessions(ctx); err == nil {
		stats.Sessions = c
	}
	if c, err := queries.CountChatMessages(ctx); err == nil {
		stats.Messages = c
	}
	if c, err := queries.CountBackgroundJobsByStatus(ctx, "failed"); err == nil {
		stats.FailedJobs = c
	}

	hours := int64(24)
	if settings, err := queries.GetAppSettings(ctx); err == nil {
		hours = int64(settings.DashboardStatsHours)
		if hours < 1 {
			hours = 24
		}
	}
	since := timestamptzSince(time.Duration(hours) * time.Hour)
	if c, err := queries.CountUsageLogChatSince(ctx, since); err == nil {
		stats.ChatRequests24h = c
	}
	if t, err := queries.SumUsageTokensChatSince(ctx, since); err == nil {
		stats.ChatTokens24h = t
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(stats)
}

type activityItem struct {
	ID          string `json:"id"`
	Timestamp   string `json:"timestamp"`
	Kind        string `json:"kind"`
	Action      string `json:"action"`
	Source      string `json:"source"`
	Status      string `json:"status"`
	User        string `json:"user"`
	Model       string `json:"model"`
	TokensIn    int32  `json:"tokens_in"`
	TokensOut   int32  `json:"tokens_out"`
	TokensTotal int32  `json:"tokens_total"`
	LatencyMs   int32  `json:"latency_ms,omitempty"`
	StatusCode  int32  `json:"status_code,omitempty"`
}

func DashboardActivity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	rows, err := queries.ListRecentUsageLog(ctx, 25)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dashboard", err)
		return
	}

	items := make([]activityItem, 0, len(rows))
	for _, row := range rows {
		st := "ok"
		if row.StatusCode.Valid && row.StatusCode.Int32 >= 400 {
			st = "error"
		}
		ts := ""
		if row.CreatedAt.Valid {
			ts = row.CreatedAt.Time.Format(time.RFC3339)
		}
		latency := int32(0)
		if row.LatencyMs.Valid {
			latency = row.LatencyMs.Int32
		}
		code := int32(0)
		if row.StatusCode.Valid {
			code = row.StatusCode.Int32
		}
		userLabel := row.UserEmail
		if row.UserName != "" {
			userLabel = row.UserName + " <" + row.UserEmail + ">"
		}
		items = append(items, activityItem{
			ID:          row.ID.String(),
			Timestamp:   ts,
			Kind:        row.Operation,
			Action:      usageActivityAction(row.Source, row.Metadata),
			Source:      row.Source,
			Status:      st,
			User:        userLabel,
			Model:       usageActivityModel(row.Source, row.Model, row.Metadata),
			TokensIn:    row.TokensIn,
			TokensOut:   row.TokensOut,
			TokensTotal: row.TokensIn + row.TokensOut,
			LatencyMs:   latency,
			StatusCode:  code,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"items": items})
}

func usageActivityAction(source string, meta []byte) string {
	switch source {
	case "agent":
		if name := usageMetaString(meta, "called_agent_name"); name != "" {
			return "agent → " + name
		}
		if name := usageMetaString(meta, "agent_name"); name != "" {
			return "agent: " + name
		}
		return "agent_run"
	case "session":
		return "ui_chat"
	default:
		return "api_chat"
	}
}

func usageActivityModel(source, model string, meta []byte) string {
	if source == "agent" {
		if agentName := usageMetaString(meta, "agent_name"); agentName != "" {
			if model != "" && model != agentName {
				return agentName + " · " + model
			}
			return agentName
		}
	}
	return model
}

func usageMetaString(meta []byte, key string) string {
	if len(meta) == 0 {
		return ""
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal(meta, &parsed); err != nil {
		return ""
	}
	v, _ := parsed[key].(string)
	return strings.TrimSpace(v)
}

type healthComponent struct {
	Status  string `json:"status"`
	Detail  string `json:"detail,omitempty"`
	Latency int64  `json:"latency_ms,omitempty"`
}

func DashboardHealth(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := collectHealthComponents(ctx)
	overall := "ok"
	for _, c := range out {
		if c.Status != "ok" {
			overall = "degraded"
			break
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":     overall,
		"components": out,
		"checked_at": time.Now().Format(time.RFC3339),
	})
}
