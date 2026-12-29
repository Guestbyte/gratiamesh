package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/sandbox/workspace"
)

type costGroup struct {
	Key              string   `json:"key"`
	Label            string   `json:"label"`
	Requests         int64    `json:"requests"`
	TokensIn         int64    `json:"tokens_in"`
	TokensOut        int64    `json:"tokens_out"`
	CostEstimate     *float64 `json:"cost_estimate"`
	UnpricedRequests int64    `json:"unpriced_requests"`
}

const costBase = `
	FROM gratia.usage_log ul
	LEFT JOIN gratia.agents a ON a.id = ul.agent_id
	LEFT JOIN gratia.llms l ON l.id = COALESCE(ul.llm_id, a.llm_id)
	LEFT JOIN gratia.users u ON u.id = ul.user_id
	WHERE ul.created_at >= $1 AND ($2 = '' OR ul.cost_center = $2)`

func queryCostGroups(ctx context.Context, key, label, extra string, since time.Time, costCenter string) ([]costGroup, error) {
	sql := fmt.Sprintf(`SELECT %s AS key, %s AS label, COUNT(*)::bigint,
		COALESCE(SUM(ul.tokens_in),0)::bigint, COALESCE(SUM(ul.tokens_out),0)::bigint,
		SUM(ul.cost_estimate)::float8, COUNT(*) FILTER (WHERE ul.cost_estimate IS NULL)::bigint
		%s %s`, key, label, costBase, extra)
	if key != "''" {
		sql += " GROUP BY 1, 2 ORDER BY 6 DESC NULLS LAST, 3 DESC, 1 LIMIT 50"
	}
	rows, err := db.Pool.Query(ctx, sql, since, costCenter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []costGroup{}
	for rows.Next() {
		var g costGroup
		if err := rows.Scan(&g.Key, &g.Label, &g.Requests, &g.TokensIn, &g.TokensOut, &g.CostEstimate, &g.UnpricedRequests); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// CostMetrics returns recorded USD costs and FinOps breakdowns.
func CostMetrics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	days := 7
	if raw := r.URL.Query().Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 365 {
			httpx.WriteError(w, http.StatusBadRequest, "days must be between 1 and 365")
			return
		}
		days = n
	}
	cc := strings.TrimSpace(r.URL.Query().Get("cost_center"))
	since := time.Now().Add(-time.Duration(days) * 24 * time.Hour)

	model := `COALESCE(NULLIF(NULLIF(TRIM(l.model_name), ''), 'undefined'), l.name, ul.model)`
	dimensions := []struct{ name, key, label, extra string }{
		{"total", "''", "''", ""},
		{"by_agent", "COALESCE(ul.agent_id::text, '')", "COALESCE(a.name, '')", ""},
		{"by_user", "ul.user_id::text", "COALESCE(NULLIF(TRIM(u.name), ''), u.email, '')", ""},
		{"by_model", model, model, ""},
		{"by_cost_center", "COALESCE(ul.cost_center, '')", "COALESCE(ul.cost_center, '')", ""},
		{"by_run", "COALESCE(ul.run_id::text, '')", "COALESCE(a.name, '')", "AND ul.run_id IS NOT NULL"},
	}
	out := map[string]any{"currency": "USD", "days": days}
	for _, d := range dimensions {
		groups, err := queryCostGroups(ctx, d.key, d.label, d.extra, since, cc)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/metrics_costs", err)
			return
		}
		if d.name == "total" {
			out[d.name] = groups[0]
		} else {
			out[d.name] = groups
		}
	}

	var configured bool
	if err := db.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT model_prices <> '{}'::jsonb FROM gratia.app_settings LIMIT 1), false)`).Scan(&configured); err != nil {
		httpx.WriteInternalError(w, "handlers/metrics_costs", err)
		return
	}
	out["model_prices_configured"] = configured

	rows, err := db.Pool.Query(ctx, `SELECT DISTINCT cost_center FROM gratia.usage_log WHERE created_at >= $1 AND cost_center IS NOT NULL ORDER BY 1`, since)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/metrics_costs", err)
		return
	}
	defer rows.Close()
	centers := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			httpx.WriteInternalError(w, "handlers/metrics_costs", err)
			return
		}
		centers = append(centers, c)
	}
	if err := rows.Err(); err != nil {
		httpx.WriteInternalError(w, "handlers/metrics_costs", err)
		return
	}
	out["cost_centers"] = centers
	if queries := db.New(db.Pool); queries != nil {
		gs := workspace.DefaultManager(queries).LoadSettings(ctx)
		if sbSummary, serr := workspace.QueryUsageSummary(ctx, db.Pool, days, gs); serr == nil {
			out["sandbox_costs"] = sbSummary
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
