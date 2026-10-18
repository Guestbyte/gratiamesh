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

type userUsageStatsResponse struct {
	TotalRequests int64 `json:"total_requests"`
	TokensIn      int64 `json:"tokens_in"`
	TokensOut     int64 `json:"tokens_out"`
	TokensTotal   int64 `json:"tokens_total"`
	UniqueModels  int64 `json:"unique_models"`
}

type userUsageRowResponse struct {
	ID          string `json:"id"`
	Timestamp   string `json:"timestamp"`
	Model       string `json:"model"`
	Source      string `json:"source"`
	TokensIn    int32  `json:"tokens_in"`
	TokensOut   int32  `json:"tokens_out"`
	TokensTotal int32  `json:"tokens_total"`
	LatencyMs   int32  `json:"latency_ms,omitempty"`
	Status      string `json:"status"`
	StatusCode  int32  `json:"status_code,omitempty"`
}

func UserUsage(w http.ResponseWriter, r *http.Request) {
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
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	if _, err := queries.GetUserByID(ctx, id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	stats := userUsageStatsResponse{}
	if s, err := queries.UsageStatsByUser(ctx, id); err == nil {
		stats.TotalRequests = s.TotalRequests
		stats.TokensIn = s.TokensIn
		stats.TokensOut = s.TokensOut
		stats.TokensTotal = s.TokensTotal
		if stats.TokensTotal == 0 {
			stats.TokensTotal = s.TokensIn + s.TokensOut
		}
		stats.UniqueModels = s.UniqueModels
	}

	rows, err := queries.ListUsageLogByUser(ctx, db.ListUsageLogByUserParams{
		UserID: id,
		Limit:  limit,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/user_usage", err)
		return
	}

	requests := make([]userUsageRowResponse, 0, len(rows))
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
		requests = append(requests, userUsageRowResponse{
			ID:          row.ID.String(),
			Timestamp:   ts,
			Model:       row.Model,
			Source:      row.Source,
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
