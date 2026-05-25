package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

type metricsWindow struct {
	Requests     int64   `json:"requests"`
	TokensIn     int64   `json:"tokens_in"`
	TokensOut    int64   `json:"tokens_out"`
	TokensTotal  int64   `json:"tokens_total"`
	UniqueUsers  int64   `json:"unique_users"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
	ErrorCount   int64   `json:"error_count"`
	ErrorRate    float64 `json:"error_rate"`
}

type metricsChatBlock struct {
	Label   string        `json:"label"`
	Source  string        `json:"source"`
	Total   metricsWindow `json:"total"`
	Last5m  metricsWindow `json:"last_5m"`
	Last24h metricsWindow `json:"last_24h"`
	Last7d  metricsWindow `json:"last_7d"`
}

type metricsPlatform struct {
	Users             int64            `json:"users"`
	Agents            int64            `json:"agents"`
	AgentsEnabled     int64            `json:"agents_enabled"`
	LLMs              int64            `json:"llms"`
	LLMsEnabled       int64            `json:"llms_enabled"`
	Knowledge         int64            `json:"knowledge"`
	KnowledgeByStatus map[string]int64 `json:"knowledge_by_status,omitempty"`
	Datasources       int64            `json:"datasources"`
	DataRetrievers    int64            `json:"data_retrievers"`
	Tools             int64            `json:"tools"`
	MCPServers        int64            `json:"mcp_servers"`
	APIKeys           int64            `json:"api_keys"`
	Sessions          int64            `json:"chat_sessions"`
	Messages          int64            `json:"chat_messages"`
	FailedJobs        int64            `json:"failed_jobs"`
	JobsPending       int64            `json:"jobs_pending"`
	JobsRunning       int64            `json:"jobs_running"`
}

type topUserRow struct {
	UserID        string `json:"user_id"`
	UserLabel     string `json:"user_label"`
	UserEmail     string `json:"user_email"`
	TotalRequests int64  `json:"total_requests"`
	TokensTotal   int64  `json:"tokens_total"`
}

type metricsSessions struct {
	Total         int64 `json:"total"`
	Active5m      int64 `json:"active_5m"`
	Active24h     int64 `json:"active_24h"`
	MessagesTotal int64 `json:"messages_total"`
}

type topLLMRow struct {
	LLMID         string `json:"llm_id"`
	LLMName       string `json:"llm_name"`
	Provider      string `json:"provider"`
	TotalRequests int64  `json:"total_requests"`
	TokensTotal   int64  `json:"tokens_total"`
}

type metricsOverviewResponse struct {
	Version          string                     `json:"version"`
	HealthStatus     string                     `json:"health_status"`
	HealthComponents map[string]healthComponent `json:"health_components"`
	Platform         metricsPlatform            `json:"platform"`
	ChatExternal     metricsChatBlock           `json:"chat_external"`
	ChatUI           metricsChatBlock           `json:"chat_ui"`
	ChatCombined     metricsChatBlock           `json:"chat_combined"`
	Sessions         metricsSessions            `json:"sessions"`
	TopLLMs24h       []topLLMRow                `json:"top_llms_24h"`
	TopUsers24h      []topUserRow               `json:"top_users_24h"`
	CheckedAt        string                     `json:"checked_at"`
}

var metricsEpoch = pgtype.Timestamptz{Time: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), Valid: true}

func MetricsOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	version := os.Getenv("GRATIA_VERSION")
	if version == "" {
		version = os.Getenv("APP_VERSION")
	}
	if version == "" {
		version = "dev"
	}

	out := metricsOverviewResponse{
		Version:          version,
		HealthStatus:     "ok",
		HealthComponents: collectHealthComponents(ctx),
		CheckedAt:        time.Now().Format(time.RFC3339),
		TopLLMs24h:       []topLLMRow{},
		TopUsers24h:      []topUserRow{},
	}

	for _, c := range out.HealthComponents {
		if c.Status != "ok" {
			out.HealthStatus = "degraded"
			break
		}
	}

	p := &out.Platform
	if c, err := queries.CountUsers(ctx); err == nil {
		p.Users = c
	}
	if c, err := queries.CountAgents(ctx); err == nil {
		p.Agents = c
	}
	if c, err := queries.CountEnabledAgents(ctx); err == nil {
		p.AgentsEnabled = c
	}
	if c, err := queries.CountLLMs(ctx); err == nil {
		p.LLMs = c
	}
	if c, err := queries.CountEnabledLLMs(ctx); err == nil {
		p.LLMsEnabled = c
	}
	if c, err := queries.CountKnowledge(ctx); err == nil {
		p.Knowledge = c
	}
	if rows, err := queries.CountKnowledgeByStatus(ctx); err == nil && len(rows) > 0 {
		p.KnowledgeByStatus = make(map[string]int64, len(rows))
		for _, row := range rows {
			p.KnowledgeByStatus[row.Status] = row.Count
		}
	}
	if c, err := queries.CountDatasources(ctx); err == nil {
		p.Datasources = c
	}
	if c, err := queries.CountDataRetrievers(ctx); err == nil {
		p.DataRetrievers = c
	}
	if c, err := queries.CountTools(ctx); err == nil {
		p.Tools = c
	}
	if c, err := queries.CountMCPServers(ctx); err == nil {
		p.MCPServers = c
	}
	if c, err := queries.CountAPIKeys(ctx); err == nil {
		p.APIKeys = c
	}
	if c, err := queries.CountChatSessions(ctx); err == nil {
		p.Sessions = c
	}
	if c, err := queries.CountChatMessages(ctx); err == nil {
		p.Messages = c
	}
	if c, err := queries.CountFailedJobs(ctx, ""); err == nil {
		p.FailedJobs = c
	}
	if c, err := queries.CountBackgroundJobsByStatus(ctx, "pending"); err == nil {
		p.JobsPending = c
	}
	if c, err := queries.CountBackgroundJobsByStatus(ctx, "running"); err == nil {
		p.JobsRunning = c
	}

	since5m := timestamptzSince(5 * time.Minute)
	since24h := timestamptzSince(24 * time.Hour)
	since7d := timestamptzSince(7 * 24 * time.Hour)

	out.ChatExternal = buildChatBlockBySource(ctx, queries, "External API (/v1/chat/completions)", "raw", since5m, since24h, since7d)
	out.ChatUI = buildChatBlockBySource(ctx, queries, "UI chat (sessions)", "session", since5m, since24h, since7d)
	out.ChatCombined = buildChatBlockCombined(ctx, queries, "All chat usage", since5m, since24h, since7d)

	if c, err := queries.CountChatSessions(ctx); err == nil {
		out.Sessions.Total = c
	}
	if c, err := queries.CountChatSessionsActiveSince(ctx, since5m); err == nil {
		out.Sessions.Active5m = c
	}
	if c, err := queries.CountChatSessionsActiveSince(ctx, since24h); err == nil {
		out.Sessions.Active24h = c
	}
	out.Sessions.MessagesTotal = p.Messages

	if rows, err := queries.TopLLMsByUsageSince(ctx, db.TopLLMsByUsageSinceParams{
		CreatedAt: since24h,
		Limit:     10,
	}); err == nil {
		for _, row := range rows {
			out.TopLLMs24h = append(out.TopLLMs24h, topLLMRow{
				LLMID:         row.LLMID.String(),
				LLMName:       row.LLMName,
				Provider:      row.Provider,
				TotalRequests: row.TotalRequests,
				TokensTotal:   row.TokensTotal,
			})
		}
	}

	if rows, err := queries.TopUsersByUsageSince(ctx, db.TopUsersByUsageSinceParams{
		CreatedAt: since24h,
		Limit:     10,
	}); err == nil {
		for _, row := range rows {
			out.TopUsers24h = append(out.TopUsers24h, topUserRow{
				UserID:        row.UserID.String(),
				UserLabel:     row.UserLabel,
				UserEmail:     row.UserEmail,
				TotalRequests: row.TotalRequests,
				TokensTotal:   row.TokensTotal,
			})
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func buildChatBlockBySource(ctx context.Context, q *db.Queries, label, source string, since5m, since24h, since7d pgtype.Timestamptz) metricsChatBlock {
	block := metricsChatBlock{
		Label:   label,
		Source:  source,
		Total:   loadChatWindow(ctx, q, source, metricsEpoch),
		Last5m:  loadChatWindow(ctx, q, source, since5m),
		Last24h: loadChatWindow(ctx, q, source, since24h),
		Last7d:  loadChatWindow(ctx, q, source, since7d),
	}
	if source == "raw" {
		if g, err := q.UsageStatsChatGlobal(ctx); err == nil {
			block.Total = metricsWindowFromGlobal(g)
		}
	}
	return block
}

func buildChatBlockCombined(ctx context.Context, q *db.Queries, label string, since5m, since24h, since7d pgtype.Timestamptz) metricsChatBlock {
	block := metricsChatBlock{
		Label:   label,
		Source:  "all",
		Total:   metricsWindow{},
		Last5m:  loadChatWindowAll(ctx, q, since5m),
		Last24h: loadChatWindowAll(ctx, q, since24h),
		Last7d:  loadChatWindowAll(ctx, q, since7d),
	}
	if g, err := q.UsageStatsChatAllGlobal(ctx); err == nil {
		block.Total = metricsWindowFromAllGlobal(g)
	}
	return block
}

func loadChatWindow(ctx context.Context, q *db.Queries, source string, since pgtype.Timestamptz) metricsWindow {
	w, err := q.UsageStatsChatWindow(ctx, db.UsageStatsChatWindowParams{CreatedAt: since, Source: source})
	if err != nil {
		return metricsWindow{}
	}
	return metricsWindowFromStats(w)
}

func loadChatWindowAll(ctx context.Context, q *db.Queries, since pgtype.Timestamptz) metricsWindow {
	w, err := q.UsageStatsChatWindowAll(ctx, since)
	if err != nil {
		return metricsWindow{}
	}
	return metricsWindowFromStatsAll(w)
}

func metricsWindowFromGlobal(g db.UsageStatsChatGlobalRow) metricsWindow {
	return metricsWindow{
		Requests:    g.TotalRequests,
		TokensIn:    g.TokensIn,
		TokensOut:   g.TokensOut,
		TokensTotal: g.TokensTotal,
		UniqueUsers: g.UniqueUsers,
	}
}

func metricsWindowFromAllGlobal(g db.UsageStatsChatAllGlobalRow) metricsWindow {
	return metricsWindow{
		Requests:    g.TotalRequests,
		TokensIn:    g.TokensIn,
		TokensOut:   g.TokensOut,
		TokensTotal: g.TokensTotal,
		UniqueUsers: g.UniqueUsers,
	}
}

func metricsWindowFromStats(w db.UsageStatsChatWindowRow) metricsWindow {
	return metricsWindowFromCounts(w.TotalRequests, w.TokensIn, w.TokensOut, w.TokensTotal, w.UniqueUsers, w.AvgLatencyMs, w.ErrorCount)
}

func metricsWindowFromStatsAll(w db.UsageStatsChatWindowAllRow) metricsWindow {
	return metricsWindowFromCounts(w.TotalRequests, w.TokensIn, w.TokensOut, w.TokensTotal, w.UniqueUsers, w.AvgLatencyMs, w.ErrorCount)
}

func metricsWindowFromCounts(req, tin, tout, tt, users int64, avgLat float64, errCount int64) metricsWindow {
	mw := metricsWindow{
		Requests:     req,
		TokensIn:     tin,
		TokensOut:    tout,
		TokensTotal:  tt,
		UniqueUsers:  users,
		AvgLatencyMs: avgLat,
		ErrorCount:   errCount,
	}
	if req > 0 {
		mw.ErrorRate = float64(errCount) / float64(req)
	}
	return mw
}
