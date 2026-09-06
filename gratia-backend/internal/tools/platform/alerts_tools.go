package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("alerts.status", actionAlertsStatus)
	register("alerts.firings.list", actionListAlertFirings)
	register("alerts.firings.get", actionGetAlertFiring)
}

// actionAlertsStatus reports SMTP configuration and 24h firing counts
// (gm_alerts_status).
func actionAlertsStatus(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	settings, err := queries.GetAppSettings(ctx)
	if err != nil {
		return "", err
	}
	since := time.Now().UTC().Add(-24 * time.Hour)
	counts, err := queries.CountAlertFiringsByStatusSince(ctx, pgtype.Timestamptz{Time: since, Valid: true})
	if err != nil {
		return "", err
	}
	byStatus := map[string]int64{}
	var total int64
	for _, c := range counts {
		byStatus[c.Status] = c.N
		total += c.N
	}
	return encodeJSON(map[string]any{
		"smtp_configured":    alerts.SMTPConfigured(settings.SmtpHost, settings.SmtpFrom),
		"has_smtp_password":  len(settings.SmtpPasswordEnc) > 0,
		"firings_24h":        total,
		"firings_by_status":  byStatus,
	})
}

// actionListAlertFirings lists recent firings with optional filters
// (gm_list_alert_firings).
func actionListAlertFirings(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit        int    `json:"limit"`
		Kind         string `json:"kind"`
		Status       string `json:"status"`
		ResourceType string `json:"resource_type"`
		Since        string `json:"since"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	limit := int32(defaultListLimit)
	if params.Limit > 0 {
		if params.Limit > maxListLimit {
			params.Limit = maxListLimit
		}
		limit = int32(params.Limit)
	}
	var kind, status, resourceType pgtype.Text
	if params.Kind != "" {
		kind = pgtype.Text{String: params.Kind, Valid: true}
	}
	if params.Status != "" {
		status = pgtype.Text{String: params.Status, Valid: true}
	}
	if params.ResourceType != "" {
		resourceType = pgtype.Text{String: params.ResourceType, Valid: true}
	}
	var since pgtype.Timestamptz
	if params.Since != "" {
		if t, err := time.Parse(time.RFC3339, params.Since); err == nil {
			since = pgtype.Timestamptz{Time: t.UTC(), Valid: true}
		}
	}
	rows, err := queries.ListAlertFirings(ctx, db.ListAlertFiringsParams{
		Limit:        limit,
		Offset:       0,
		Kind:         kind,
		Status:       status,
		ResourceType: resourceType,
		Since:        since,
	})
	if err != nil {
		return "", err
	}
	total, err := queries.CountAlertFirings(ctx, db.CountAlertFiringsParams{
		Kind:         kind,
		Status:       status,
		ResourceType: resourceType,
		Since:        since,
	})
	if err != nil {
		return "", err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		out = append(out, firingToMap(r))
	}
	return encodeJSON(map[string]any{"items": out, "total": total, "count": len(out)})
}

// actionGetAlertFiring returns one firing by id (gm_get_alert_firing).
func actionGetAlertFiring(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if params.ID == "" {
		return "", fmt.Errorf("id is required")
	}
	id, err := uuid.Parse(params.ID)
	if err != nil {
		return "", fmt.Errorf("invalid firing id")
	}
	row, err := queries.GetAlertFiringByID(ctx, id)
	if err != nil {
		return "", err
	}
	return encodeJSON(firingToMap(row))
}

func firingToMap(row db.GratiaAlertFiring) map[string]any {
	out := map[string]any{
		"id":            row.ID.String(),
		"kind":          row.Kind,
		"severity":      row.Severity,
		"resource_type": row.ResourceType,
		"resource_id":   row.ResourceID,
		"dedupe_key":    row.DedupeKey,
		"status":        row.Status,
		"skip_reason":   row.SkipReason,
		"channel":       row.Channel,
		"recipients":    json.RawMessage(row.Recipients),
		"payload":       json.RawMessage(row.Payload),
		"error_message": row.ErrorMessage,
		"created_at":    row.CreatedAt.Time.UTC().Format(time.RFC3339),
	}
	if row.SentAt.Valid {
		out["sent_at"] = row.SentAt.Time.UTC().Format(time.RFC3339)
	}
	return out
}