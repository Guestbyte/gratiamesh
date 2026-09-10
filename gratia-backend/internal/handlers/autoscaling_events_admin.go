package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/jackc/pgx/v5/pgtype"
)

// AutoscalingEventItem is a JSON-friendly autoscaling_events row.
type AutoscalingEventItem struct {
	ID               int64           `json:"id"`
	TargetType       string          `json:"target_type"`
	TargetID         *string         `json:"target_id,omitempty"`
	TargetName       string          `json:"target_name"`
	Observed         json.RawMessage `json:"observed"`
	PreviousReplicas *int32          `json:"previous_replicas,omitempty"`
	DesiredReplicas  int32           `json:"desired_replicas"`
	AppliedReplicas  *int32          `json:"applied_replicas,omitempty"`
	Reason           string          `json:"reason"`
	DryRun           bool            `json:"dry_run"`
	CreatedAt        time.Time       `json:"created_at"`
}

// AutoscalingEventsListResponse is the admin list of scaler audit events.
type AutoscalingEventsListResponse struct {
	Items   []AutoscalingEventItem `json:"items"`
	Total   int64                  `json:"total"`
	Summary map[string]int64       `json:"summary_24h"`
}

// ListAutoscalingEventsAdmin returns recent autoscaling_events (admin).
func ListAutoscalingEventsAdmin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)

	targetType := strings.TrimSpace(r.URL.Query().Get("target_type"))
	dryRunFilter := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("dry_run")))
	switch dryRunFilter {
	case "1", "yes":
		dryRunFilter = "true"
	case "0", "no":
		dryRunFilter = "false"
	}
	limit, offset := httpx.ParsePagination(r, 50, 200)

	filter := db.ListAutoscalingEventsParams{
		TargetType:   pgtype.Text{String: targetType, Valid: targetType != ""},
		DryRunFilter: pgtype.Text{String: dryRunFilter, Valid: dryRunFilter != ""},
		Limit:        int32(limit),
		Offset:       int32(offset),
	}

	rows, err := q.ListAutoscalingEvents(ctx, filter)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/autoscaling_events_admin", err)
		return
	}

	total, err := q.CountAutoscalingEvents(ctx, db.CountAutoscalingEventsParams{
		TargetType:   filter.TargetType,
		DryRunFilter: filter.DryRunFilter,
	})
	if err != nil {
		total = int64(len(rows))
	}

	summary := map[string]int64{"api": 0, "worker": 0, "sandbox": 0}
	if srows, err := q.AutoscalingEventsSummary(ctx); err == nil {
		for _, row := range srows {
			summary[row.TargetType] = row.Count
		}
	}

	items := make([]AutoscalingEventItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, autoscalingEventFromRow(row))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(AutoscalingEventsListResponse{
		Items:   items,
		Total:   total,
		Summary: summary,
	})
}

func autoscalingEventFromRow(row db.GratiaAutoscalingEvent) AutoscalingEventItem {
	item := AutoscalingEventItem{
		ID:              row.ID,
		TargetType:      row.TargetType,
		TargetName:      row.TargetName,
		DesiredReplicas: row.DesiredReplicas,
		Reason:          row.Reason,
		DryRun:          row.DryRun,
		Observed:        json.RawMessage(row.Observed),
	}
	if len(item.Observed) == 0 {
		item.Observed = json.RawMessage("{}")
	}
	if row.TargetID.Valid {
		s := row.TargetID.UUID.String()
		item.TargetID = &s
	}
	if row.PreviousReplicas.Valid {
		v := row.PreviousReplicas.Int32
		item.PreviousReplicas = &v
	}
	if row.AppliedReplicas.Valid {
		v := row.AppliedReplicas.Int32
		item.AppliedReplicas = &v
	}
	if row.CreatedAt.Valid {
		item.CreatedAt = row.CreatedAt.Time
	}
	return item
}
