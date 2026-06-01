package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type llmUsageStatsResponse struct {
	TotalRequests int64 `json:"total_requests"`
	TokensIn      int64 `json:"tokens_in"`
	TokensOut     int64 `json:"tokens_out"`
	TokensTotal   int64 `json:"tokens_total"`
	UniqueUsers   int64 `json:"unique_users"`
}

type llmUsageRowResponse struct {
	ID          string `json:"id"`
	Timestamp   string `json:"timestamp"`
	User        string `json:"user"`
	Model       string `json:"model"`
	TokensIn    int32  `json:"tokens_in"`
	TokensOut   int32  `json:"tokens_out"`
	TokensTotal int32  `json:"tokens_total"`
	LatencyMs   int32  `json:"latency_ms,omitempty"`
	Status      string `json:"status"`
	StatusCode  int32  `json:"status_code,omitempty"`
}

func LLMUsage(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	limit := int32(50)
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if _, err := queries.GetLLMByID(ctx, id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	stats := llmUsageStatsResponse{}
	if s, err := queries.UsageStatsByLLM(ctx, uuid.NullUUID{UUID: id, Valid: true}); err == nil {
		stats.TotalRequests = s.TotalRequests
		stats.TokensIn = s.TokensIn
		stats.TokensOut = s.TokensOut
		stats.TokensTotal = s.TokensTotal
		if stats.TokensTotal == 0 {
			stats.TokensTotal = s.TokensIn + s.TokensOut
		}
		stats.UniqueUsers = s.UniqueUsers
	}

	rows, err := queries.ListUsageLogByLLM(ctx, db.ListUsageLogByLLMParams{
		LLMID: uuid.NullUUID{UUID: id, Valid: true},
		Limit: limit,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_usage", err)
		return
	}

	requests := make([]llmUsageRowResponse, 0, len(rows))
	for _, row := range rows {
		st := "ok"
		if row.StatusCode.Valid && row.StatusCode.Int32 >= 400 {
			st = "error"
		}
		ts := ""
		if row.CreatedAt.Valid {
			ts = row.CreatedAt.Time.Format(time.RFC3339)
		}
		userLabel := row.UserEmail
		if row.UserName != "" {
			userLabel = row.UserName
		}
		latency := int32(0)
		if row.LatencyMs.Valid {
			latency = row.LatencyMs.Int32
		}
		code := int32(0)
		if row.StatusCode.Valid {
			code = row.StatusCode.Int32
		}
		requests = append(requests, llmUsageRowResponse{
			ID:          row.ID.String(),
			Timestamp:   ts,
			User:        userLabel,
			Model:       row.Model,
			TokensIn:    row.TokensIn,
			TokensOut:   row.TokensOut,
			TokensTotal: row.TokensIn + row.TokensOut,
			LatencyMs:   latency,
			Status:      st,
			StatusCode:  code,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"stats":    stats,
		"requests": requests,
	})
}
