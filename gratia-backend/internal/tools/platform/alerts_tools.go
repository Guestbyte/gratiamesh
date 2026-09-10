package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/appsettings"
	"gratia/internal/audit"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("alerts.status", actionAlertsStatus)
	register("alerts.rules.list", actionListAlertRules)
	register("alerts.rules.update", actionUpdateAlertRules)
	register("alerts.firings.list", actionListAlertFirings)
	register("alerts.firings.get", actionGetAlertFiring)
	register("alerts.firings.bulk_delete", actionBulkDeleteAlertFirings)
	register("alerts.test", actionTestAlertChannel)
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
		"smtp_configured":   alerts.SMTPConfigured(settings.SmtpHost, settings.SmtpFrom),
		"has_smtp_password": len(settings.SmtpPasswordEnc) > 0,
		"firings_24h":       total,
		"firings_by_status": byStatus,
	})
}

// actionListAlertRules returns the fixed system catalog with resolved config
// (gm_list_alert_rules). System default is opt-in (enabled=false).
func actionListAlertRules(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	row, err := queries.GetAppSettings(ctx)
	if err != nil {
		return "", err
	}
	rules := make([]map[string]any, 0, len(alerts.SystemRules))
	enabledN := 0
	for _, def := range alerts.SystemRules {
		cfg := alerts.ResolveRuleConfig(row.AlertRules, def.Kind, &def)
		if cfg.Enabled {
			enabledN++
		}
		rules = append(rules, map[string]any{
			"kind":       def.Kind,
			"label_key":  def.LabelKey,
			"desc_key":   def.DescKey,
			"enabled":    cfg.Enabled,
			"window_min": cfg.WindowMin,
			"threshold":  cfg.Threshold,
			"severity":   cfg.Severity,
			"defaults": map[string]any{
				"enabled":    false,
				"window_min": def.WindowMin,
				"threshold":  def.Threshold,
				"severity":   def.Severity,
			},
		})
	}
	return encodeJSON(map[string]any{
		"rules":        rules,
		"count":        len(rules),
		"enabled":      enabledN,
		"stored":       alerts.RawRulesJSON(row.AlertRules),
		"default_mode": "opt_in_disabled",
	})
}

// actionUpdateAlertRules patches app_settings.alert_rules (gm_update_alert_rules).
// Pass alert_rules object (full replace after normalize) or reset=true for {}.
func actionUpdateAlertRules(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		AlertRules json.RawMessage `json:"alert_rules"`
		Reset      bool            `json:"reset"`
		Confirm    bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "alerts.rules.update"); err != nil {
		return "", err
	}
	raw := params.AlertRules
	if params.Reset {
		raw = json.RawMessage(`{}`)
	}
	if len(raw) == 0 {
		return "", fmt.Errorf("alert_rules or reset=true is required")
	}
	norm, err := alerts.NormalizeAlertRules(raw)
	if err != nil {
		return "", err
	}
	row, err := queries.GetAppSettings(ctx)
	if err != nil {
		return "", err
	}
	patchRaw := json.RawMessage(norm)
	updated, err := queries.UpdateAppSettings(ctx, appsettings.Apply(row, appsettings.Patch{
		AlertRules: &patchRaw,
	}))
	if err != nil {
		return "", fmt.Errorf("update alert_rules: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "update",
		ResourceType: "app_settings",
		ResourceID:   "singleton",
		ResourceName: "app_settings",
		Summary:      "updated alert_rules",
	})
	enabledN := 0
	for _, def := range alerts.SystemRules {
		if alerts.ResolveRuleConfig(updated.AlertRules, def.Kind, &def).Enabled {
			enabledN++
		}
	}
	return encodeJSON(map[string]any{
		"ok":      true,
		"stored":  alerts.RawRulesJSON(updated.AlertRules),
		"count":   len(alerts.SystemRules),
		"enabled": enabledN,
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

// actionBulkDeleteAlertFirings deletes firings by id (gm_delete_alert_firings).
func actionBulkDeleteAlertFirings(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		IDs     []string `json:"ids"`
		Confirm bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "alerts.firings.bulk_delete"); err != nil {
		return "", err
	}
	if len(params.IDs) == 0 {
		return "", fmt.Errorf("ids is required")
	}
	const maxIDs = 200
	if len(params.IDs) > maxIDs {
		return "", fmt.Errorf("too many ids (max %d)", maxIDs)
	}
	ids := make([]uuid.UUID, 0, len(params.IDs))
	seen := map[uuid.UUID]struct{}{}
	for _, s := range params.IDs {
		id, err := uuid.Parse(s)
		if err != nil {
			return "", fmt.Errorf("invalid firing id")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	n, err := queries.DeleteAlertFiringsByIDs(ctx, ids)
	if err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "delete",
		ResourceType: "alert_firing",
		ResourceID:   "bulk",
		ResourceName: "alert_firings",
		Summary:      fmt.Sprintf("deleted %d alert firings", n),
	})
	return encodeJSON(map[string]any{
		"ok":        true,
		"requested": len(ids),
		"deleted":   int(n),
	})
}

// actionTestAlertChannel sends a test SMTP email (gm_test_alert_channel).
func actionTestAlertChannel(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		To      string `json:"to"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "alerts.test"); err != nil {
		return "", err
	}
	if err := (alerts.Service{Q: queries}).TestChannel(ctx, params.To); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "test",
		ResourceType: "alert_channel",
		ResourceID:   "smtp",
		ResourceName: "smtp",
		Summary:      "sent SMTP channel test",
	})
	return encodeJSON(map[string]any{"ok": true})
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
