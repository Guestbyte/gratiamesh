package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gratia/internal/build"
	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("dashboard.stats", actionDashboardStats)
	register("metrics.overview", actionMetricsOverview)
	register("usage.by_llm", actionUsageByLLM)
	register("usage.by_user", actionUsageByUser)
	register("usage.by_agent", actionUsageByAgent)
	register("usage.timeseries", actionUsageTimeseries)
	register("tool_invocations.error_rate", actionToolErrorRate)
}

func actionDashboardStats(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	out := map[string]interface{}{}
	if c, err := queries.CountUsers(ctx); err == nil {
		out["users"] = c
	}
	if c, err := queries.CountAgents(ctx); err == nil {
		out["agents"] = c
	}
	if c, err := queries.CountLLMs(ctx); err == nil {
		out["llms"] = c
	}
	if c, err := queries.CountKnowledge(ctx); err == nil {
		out["knowledge"] = c
	}
	if c, err := queries.CountDatasources(ctx); err == nil {
		out["datasources"] = c
	}
	if c, err := queries.CountChatSessions(ctx); err == nil {
		out["sessions"] = c
	}
	if c, err := queries.CountChatMessages(ctx); err == nil {
		out["messages"] = c
	}
	if c, err := queries.CountBackgroundJobsByStatus(ctx, "failed"); err == nil {
		out["failedJobs"] = c
	}
	hours := int64(24)
	if settings, err := queries.GetAppSettings(ctx); err == nil && settings.DashboardStatsHours > 0 {
		hours = int64(settings.DashboardStatsHours)
	}
	since := pgtype.Timestamptz{Time: time.Now().UTC().Add(-time.Duration(hours) * time.Hour), Valid: true}
	if c, err := queries.CountUsageLogChatSince(ctx, since); err == nil {
		out["chatRequestsWindow"] = c
	}
	if t, err := queries.SumUsageTokensChatSince(ctx, since); err == nil {
		out["chatTokensWindow"] = t
	}
	out["windowHours"] = hours
	return encodeJSON(out)
}

func actionMetricsOverview(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	health := map[string]metrics.HealthComponent{}
	if db.Pool == nil {
		health["db"] = metrics.HealthComponent{Status: "not_connected"}
	} else if err := db.Pool.Ping(ctx); err != nil {
		health["db"] = metrics.HealthComponent{Status: "unavailable"}
	} else {
		health["db"] = metrics.HealthComponent{Status: "ok"}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	st, _, lat := storage.Probe(probeCtx)
	cancel()
	hc := metrics.HealthComponent{Status: st}
	if lat > 0 {
		hc.Latency = lat
	}
	health["storage"] = hc

	out := metrics.BuildOverview(ctx, queries, build.Version, health)
	return encodeJSON(out)
}

func actionUsageByLLM(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Days int    `json:"days"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	llm, err := resolveLLM(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	stats, err := queries.UsageStatsByLLM(ctx, uuid.NullUUID{UUID: llm.ID, Valid: true})
	if err != nil {
		return "", err
	}
	days := clampDays(params.Days, 7)
	since := pgtype.Timestamptz{Time: time.Now().UTC().AddDate(0, 0, -days), Valid: true}
	windowTokens, _ := queries.SumUsageTokensForLLMSince(ctx, db.SumUsageTokensForLLMSinceParams{
		LLMID:     uuid.NullUUID{UUID: llm.ID, Valid: true},
		CreatedAt: since,
	})
	return encodeJSON(map[string]interface{}{
		"llmId":         llm.ID.String(),
		"llmName":       llm.Name,
		"totalRequests": stats.TotalRequests,
		"tokensIn":      stats.TokensIn,
		"tokensOut":     stats.TokensOut,
		"tokensTotal":   stats.TokensTotal,
		"uniqueUsers":   stats.UniqueUsers,
		"windowDays":    days,
		"windowTokens":  windowTokens,
	})
}

func actionUsageByUser(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Days  int    `json:"days"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	user, err := resolveUser(ctx, queries, params.ID, params.Email)
	if err != nil {
		return "", err
	}
	stats, err := queries.UsageStatsByUser(ctx, user.ID)
	if err != nil {
		return "", err
	}
	days := clampDays(params.Days, 7)
	since := pgtype.Timestamptz{Time: time.Now().UTC().AddDate(0, 0, -days), Valid: true}
	windowTokens, _ := queries.SumUsageTokensForUserSince(ctx, db.SumUsageTokensForUserSinceParams{
		UserID:    user.ID,
		CreatedAt: since,
	})
	return encodeJSON(map[string]interface{}{
		"userId":        user.ID.String(),
		"email":         user.Email,
		"name":          user.Name,
		"totalRequests": stats.TotalRequests,
		"tokensIn":      stats.TokensIn,
		"tokensOut":     stats.TokensOut,
		"tokensTotal":   stats.TokensTotal,
		"windowDays":    days,
		"windowTokens":  windowTokens,
	})
}

func actionUsageByAgent(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID        string `json:"id"`
		Indicator string `json:"indicator"`
		Days      int    `json:"days"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	agent, err := resolveAgent(ctx, queries, params.ID, params.Indicator)
	if err != nil {
		return "", err
	}
	days := clampDays(params.Days, 7)
	since := pgtype.Timestamptz{Time: time.Now().UTC().AddDate(0, 0, -days), Valid: true}
	tokens, err := queries.SumUsageTokensForAgentSince(ctx, db.SumUsageTokensForAgentSinceParams{
		AgentID:   uuid.NullUUID{UUID: agent.ID, Valid: true},
		CreatedAt: since,
	})
	if err != nil {
		return "", err
	}
	return encodeJSON(map[string]interface{}{
		"agentId":        agent.ID.String(),
		"agentIndicator": agent.Indicator,
		"agentName":      agent.Name,
		"windowDays":     days,
		"windowTokens":   tokens,
	})
}

func actionUsageTimeseries(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Days int `json:"days"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	days := clampDays(params.Days, 14)
	since := pgtype.Timestamptz{Time: time.Now().UTC().AddDate(0, 0, -days), Valid: true}
	rows, err := queries.UsageTokensByDaySince(ctx, since)
	if err != nil {
		return "", err
	}
	points := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		day := ""
		if r.Day.Valid {
			day = r.Day.Time.Format("2006-01-02")
		}
		points = append(points, map[string]interface{}{
			"day":         day,
			"requests":    r.Requests,
			"tokensIn":    r.TokensIn,
			"tokensOut":   r.TokensOut,
			"tokensTotal": r.TokensTotal,
		})
	}
	return encodeJSON(map[string]interface{}{
		"days":   days,
		"count":  len(points),
		"series": points,
	})
}

func actionToolErrorRate(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	limit := clampLimit(params.Limit)
	if limit > 20 {
		limit = 20
	}
	rows, err := queries.ListToolInvocations(ctx, 200)
	if err != nil {
		return "", err
	}
	type agg struct {
		Total  int
		Failed int
	}
	byTool := map[string]*agg{}
	order := []string{}
	for _, r := range rows {
		a := byTool[r.ToolName]
		if a == nil {
			a = &agg{}
			byTool[r.ToolName] = a
			order = append(order, r.ToolName)
		}
		a.Total++
		if !r.Ok {
			a.Failed++
		}
	}
	items := make([]map[string]interface{}, 0, len(order))
	for _, name := range order {
		a := byTool[name]
		rate := 0.0
		if a.Total > 0 {
			rate = float64(a.Failed) / float64(a.Total)
		}
		items = append(items, map[string]interface{}{
			"toolName":  name,
			"total":     a.Total,
			"failed":    a.Failed,
			"errorRate": rate,
		})
		if len(items) >= int(limit) {
			break
		}
	}
	return encodeJSON(map[string]interface{}{
		"sampleSize": len(rows),
		"count":      len(items),
		"tools":      items,
	})
}

func clampDays(n, def int) int {
	if n <= 0 {
		return def
	}
	if n > 90 {
		return 90
	}
	return n
}

func resolveLLM(ctx context.Context, queries *db.Queries, idStr, name string) (db.GratiaLLM, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return db.GratiaLLM{}, fmt.Errorf("invalid llm id")
		}
		llm, err := queries.GetLLMByID(ctx, id)
		if err != nil {
			return db.GratiaLLM{}, fmt.Errorf("llm not found")
		}
		return llm, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return db.GratiaLLM{}, fmt.Errorf("provide id or name")
	}
	llm, err := queries.GetLLMByName(ctx, name)
	if err != nil {
		return db.GratiaLLM{}, fmt.Errorf("llm not found")
	}
	return llm, nil
}

func resolveUser(ctx context.Context, queries *db.Queries, idStr, email string) (db.GratiaUser, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return db.GratiaUser{}, fmt.Errorf("invalid user id")
		}
		user, err := queries.GetUserByID(ctx, id)
		if err != nil {
			return db.GratiaUser{}, fmt.Errorf("user not found")
		}
		return user, nil
	}
	email = strings.TrimSpace(email)
	if email == "" {
		return db.GratiaUser{}, fmt.Errorf("provide id or email")
	}
	user, err := queries.GetUserByEmail(ctx, email)
	if err != nil {
		return db.GratiaUser{}, fmt.Errorf("user not found")
	}
	return user, nil
}
