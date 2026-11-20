// Package metrics builds the in-app dashboard payload from the gratia.*
// tables. It is pure aggregation logic that depends on *db.Queries and
// nothing HTTP-related — the matching handler in internal/handlers/
// only does transport: gather inputs (version, health), call BuildOverview,
// encode JSON.
//
// JSON field names match the v1 dashboard contract; do not rename them
// without coordinating with the SPA in gratia-frontend.
package metrics

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Epoch is the "since beginning of time" timestamp used by total-window
// queries. Year 2000 is far enough back that no real row predates it.
var Epoch = pgtype.Timestamptz{Time: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), Valid: true}

// Window groups the usage stats for a given time slice (5m / 24h / 7d / total).
type Window struct {
	Requests     int64   `json:"requests"`
	TokensIn     int64   `json:"tokens_in"`
	TokensOut    int64   `json:"tokens_out"`
	TokensTotal  int64   `json:"tokens_total"`
	UniqueUsers  int64   `json:"unique_users"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
	ErrorCount   int64   `json:"error_count"`
	ErrorRate    float64 `json:"error_rate"`
}

// ChatBlock packs the four windows (total + last 5m/24h/7d) for one
// source flavour (raw external API, UI sessions, or combined).
type ChatBlock struct {
	Label   string `json:"label"`
	Source  string `json:"source"`
	Total   Window `json:"total"`
	Last5m  Window `json:"last_5m"`
	Last24h Window `json:"last_24h"`
	Last7d  Window `json:"last_7d"`
}

// Platform summarises row counts across the major domain tables.
// KnowledgeByStatus is optional because empty maps render as `null` in JSON
// and the SPA already handles that branch.
type Platform struct {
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
	Channels          int64            `json:"channels"`
	ChannelsEnabled   int64            `json:"channels_enabled"`
	Sessions          int64            `json:"chat_sessions"`
	Messages          int64            `json:"chat_messages"`
	FailedJobs        int64            `json:"failed_jobs"`
	JobsPending       int64            `json:"jobs_pending"`
	JobsRunning       int64            `json:"jobs_running"`
	HITLPending       int64            `json:"hitl_pending"`
}

// Sessions tracks chat session activity over time.
type Sessions struct {
	Total         int64 `json:"total"`
	Active5m      int64 `json:"active_5m"`
	Active24h     int64 `json:"active_24h"`
	MessagesTotal int64 `json:"messages_total"`
}

// TopLLM is one row of the "top LLMs by usage" leaderboard.
type TopLLM struct {
	LLMID         string `json:"llm_id"`
	LLMName       string `json:"llm_name"`
	Provider      string `json:"provider"`
	TotalRequests int64  `json:"total_requests"`
	TokensTotal   int64  `json:"tokens_total"`
}

// TopUser is one row of the "top users by usage" leaderboard.
type TopUser struct {
	UserID        string `json:"user_id"`
	UserLabel     string `json:"user_label"`
	UserEmail     string `json:"user_email"`
	TotalRequests int64  `json:"total_requests"`
	TokensTotal   int64  `json:"tokens_total"`
}

// HealthComponent describes a single dependency probe result. Shape
// mirrors handlers.healthComponent so conversion is a struct-field copy.
type HealthComponent struct {
	Status  string `json:"status"`
	Detail  string `json:"detail,omitempty"`
	Latency int64  `json:"latency_ms,omitempty"`
}

// Overview is the payload returned by /api/v1/metrics/overview.
type Overview struct {
	Version          string                     `json:"version"`
	HealthStatus     string                     `json:"health_status"`
	HealthComponents map[string]HealthComponent `json:"health_components"`
	Platform         Platform                   `json:"platform"`
	ChatExternal     ChatBlock                  `json:"chat_external"`
	ChatUI           ChatBlock                  `json:"chat_ui"`
	ChatCombined     ChatBlock                  `json:"chat_combined"`
	Sessions         Sessions                   `json:"sessions"`
	TopLLMs24h       []TopLLM                   `json:"top_llms_24h"`
	TopUsers24h      []TopUser                  `json:"top_users_24h"`
	GrafanaURL       string                     `json:"grafana_url,omitempty"`
	CheckedAt        string                     `json:"checked_at"`
}
