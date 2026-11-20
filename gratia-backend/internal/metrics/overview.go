package metrics

import (
	"context"
	"os"
	"strings"
	"time"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

// BuildOverview assembles the full /api/v1/metrics/overview payload.
//
// Inputs:
//   - version: the SemVer/build id surfaced in the UI footer.
//   - health: result of the dependency probes; HealthStatus is derived
//     from this map (any non-ok component → "degraded").
//
// The function is intentionally tolerant: every DB call is best-effort
// and on error leaves the corresponding counter at its zero value, so a
// transient stats query failure never breaks the whole dashboard.
func BuildOverview(ctx context.Context, q *db.Queries, version string, health map[string]HealthComponent) Overview {
	out := Overview{
		Version:          version,
		HealthStatus:     "ok",
		HealthComponents: health,
		GrafanaURL:       strings.TrimSpace(os.Getenv("GRATIA_GRAFANA_PUBLIC_URL")),
		CheckedAt:        time.Now().Format(time.RFC3339),
		TopLLMs24h:       []TopLLM{},
		TopUsers24h:      []TopUser{},
	}

	for _, c := range health {
		if c.Status != "ok" {
			out.HealthStatus = "degraded"
			break
		}
	}

	loadPlatform(ctx, q, &out.Platform)

	since5m := sinceWindow(5 * time.Minute)
	since24h := sinceWindow(24 * time.Hour)
	since7d := sinceWindow(7 * 24 * time.Hour)

	out.ChatExternal = BuildChatBlockBySource(ctx, q, "External API (/v1/chat/completions)", "raw", since5m, since24h, since7d)
	out.ChatUI = BuildChatBlockBySource(ctx, q, "UI chat (sessions)", "session", since5m, since24h, since7d)
	out.ChatCombined = BuildChatBlockCombined(ctx, q, "All chat usage", since5m, since24h, since7d)

	out.Sessions = loadSessions(ctx, q, since5m, since24h, out.Platform.Messages)
	out.TopLLMs24h = loadTopLLMs(ctx, q, since24h)
	out.TopUsers24h = loadTopUsers(ctx, q, since24h)

	return out
}

// sinceWindow returns a pgtype.Timestamptz at now-d, used by the chat
// windowed queries. Exported as a small helper to keep BuildOverview
// readable; the handler doesn't need its own copy.
func sinceWindow(d time.Duration) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Now().Add(-d), Valid: true}
}

func loadPlatform(ctx context.Context, q *db.Queries, p *Platform) {
	if c, err := q.CountUsers(ctx); err == nil {
		p.Users = c
	}
	if c, err := q.CountAgents(ctx); err == nil {
		p.Agents = c
	}
	if c, err := q.CountEnabledAgents(ctx); err == nil {
		p.AgentsEnabled = c
	}
	if c, err := q.CountLLMs(ctx); err == nil {
		p.LLMs = c
	}
	if c, err := q.CountEnabledLLMs(ctx); err == nil {
		p.LLMsEnabled = c
	}
	if c, err := q.CountKnowledge(ctx); err == nil {
		p.Knowledge = c
	}
	if rows, err := q.CountKnowledgeByStatus(ctx); err == nil && len(rows) > 0 {
		p.KnowledgeByStatus = make(map[string]int64, len(rows))
		for _, row := range rows {
			p.KnowledgeByStatus[row.Status] = row.Count
		}
	}
	if c, err := q.CountDatasources(ctx); err == nil {
		p.Datasources = c
	}
	if c, err := q.CountDataRetrievers(ctx); err == nil {
		p.DataRetrievers = c
	}
	if c, err := q.CountTools(ctx); err == nil {
		p.Tools = c
	}
	if c, err := q.CountMCPServers(ctx); err == nil {
		p.MCPServers = c
	}
	if c, err := q.CountAPIKeys(ctx); err == nil {
		p.APIKeys = c
	}
	if counts, err := q.CountAgentChannels(ctx); err == nil {
		p.Channels = counts.Total
		p.ChannelsEnabled = counts.Enabled
	}
	if c, err := q.CountChatSessions(ctx); err == nil {
		p.Sessions = c
	}
	if c, err := q.CountChatMessages(ctx); err == nil {
		p.Messages = c
	}
	if c, err := q.CountBackgroundJobsByStatus(ctx, "failed"); err == nil {
		p.FailedJobs = c
	}
	if c, err := q.CountBackgroundJobsByStatus(ctx, "pending"); err == nil {
		p.JobsPending = c
	}
	if c, err := q.CountBackgroundJobsByStatus(ctx, "running"); err == nil {
		p.JobsRunning = c
	}
	if c, err := q.CountPendingHITLRequests(ctx); err == nil {
		p.HITLPending = c
	}
}

func loadSessions(ctx context.Context, q *db.Queries, since5m, since24h pgtype.Timestamptz, messagesTotal int64) Sessions {
	out := Sessions{MessagesTotal: messagesTotal}
	if c, err := q.CountChatSessions(ctx); err == nil {
		out.Total = c
	}
	if c, err := q.CountChatSessionsActiveSince(ctx, since5m); err == nil {
		out.Active5m = c
	}
	if c, err := q.CountChatSessionsActiveSince(ctx, since24h); err == nil {
		out.Active24h = c
	}
	return out
}

func loadTopLLMs(ctx context.Context, q *db.Queries, since pgtype.Timestamptz) []TopLLM {
	out := []TopLLM{}
	rows, err := q.TopLLMsByUsageSince(ctx, db.TopLLMsByUsageSinceParams{
		CreatedAt: since,
		Limit:     10,
	})
	if err != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, TopLLM{
			LLMID:         row.LLMID.String(),
			LLMName:       row.LLMName,
			Provider:      row.Provider,
			TotalRequests: row.TotalRequests,
			TokensTotal:   row.TokensTotal,
		})
	}
	return out
}

func loadTopUsers(ctx context.Context, q *db.Queries, since pgtype.Timestamptz) []TopUser {
	out := []TopUser{}
	rows, err := q.TopUsersByUsageSince(ctx, db.TopUsersByUsageSinceParams{
		CreatedAt: since,
		Limit:     10,
	})
	if err != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, TopUser{
			UserID:        row.UserID.String(),
			UserLabel:     row.UserLabel,
			UserEmail:     row.UserEmail,
			TotalRequests: row.TotalRequests,
			TokensTotal:   row.TokensTotal,
		})
	}
	return out
}
