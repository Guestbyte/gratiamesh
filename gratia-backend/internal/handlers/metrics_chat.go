package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"gratia/internal/db"
)

type chatMetricsResponse struct {
	TotalRequests int64   `json:"total_requests"`
	TokensIn      int64   `json:"tokens_in"`
	TokensOut     int64   `json:"tokens_out"`
	TokensTotal   int64   `json:"tokens_total"`
	UniqueUsers   int64   `json:"unique_users"`
	Requests24h   int64   `json:"requests_24h"`
	Tokens24h     int64   `json:"tokens_24h"`
	Requests7d    int64   `json:"requests_7d"`
	ErrorRate24h  float64 `json:"error_rate_24h"`
}

func ChatMetrics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	out := chatMetricsResponse{}
	if g, err := queries.UsageStatsChatGlobal(ctx); err == nil {
		out.TotalRequests = g.TotalRequests
		out.TokensIn = g.TokensIn
		out.TokensOut = g.TokensOut
		out.TokensTotal = g.TokensTotal
		out.UniqueUsers = g.UniqueUsers
	}

	since24h := timestamptzSince(24 * time.Hour)
	if c, err := queries.CountUsageLogChatSince(ctx, since24h); err == nil {
		out.Requests24h = c
	}
	if t, err := queries.SumUsageTokensChatSince(ctx, since24h); err == nil {
		out.Tokens24h = t
	}
	since7d := timestamptzSince(7 * 24 * time.Hour)
	if c, err := queries.CountUsageLogChatSince(ctx, since7d); err == nil {
		out.Requests7d = c
	}

	rows, err := queries.ListRecentUsageLog(ctx, 200)
	if err == nil && len(rows) > 0 {
		var errors24h, total24h int64
		cutoff := time.Now().Add(-24 * time.Hour)
		for _, row := range rows {
			if !row.CreatedAt.Valid || row.CreatedAt.Time.Before(cutoff) {
				continue
			}
			if row.Operation != "chat" || row.Source != "raw" {
				continue
			}
			total24h++
			if row.StatusCode.Valid && row.StatusCode.Int32 >= 400 {
				errors24h++
			}
		}
		if total24h > 0 {
			out.ErrorRate24h = float64(errors24h) / float64(total24h)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
