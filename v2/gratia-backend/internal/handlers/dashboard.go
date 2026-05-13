package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// DashboardStatsResponse representa los KPIs del dashboard.
type DashboardStatsResponse struct {
	Users        int64 `json:"users"`
	Agents       int64 `json:"agents"`
	LLMs         int64 `json:"llms"`
	Knowledge    int64 `json:"knowledge"`
	Datasources  int64 `json:"datasources"`
	Sessions     int64 `json:"sessions"`
	Messages     int64 `json:"messages"`
	FailedJobs   int64 `json:"failed_jobs"`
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
	if c, err := queries.CountLLMProviders(ctx); err == nil {
		stats.LLMs = c
	}
	if c, err := queries.CountKnowledge(ctx); err == nil {
		stats.Knowledge = c
	}
	if c, err := queries.CountDatasources(ctx); err == nil {
		stats.Datasources = c
	}
	if c, err := queries.CountChatSessionsByUser(ctx, uuid.Nil); err == nil {
		stats.Sessions = c
	}
	if c, err := queries.CountChatMessagesBySession(ctx, uuid.Nil); err == nil {
		stats.Messages = c
	}
	if c, err := queries.CountFailedJobs(ctx, ""); err == nil {
		stats.FailedJobs = c
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(stats)
}
