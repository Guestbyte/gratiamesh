package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type alertFiringResponse struct {
	ID           string          `json:"id"`
	Kind         string          `json:"kind"`
	Severity     string          `json:"severity"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	DedupeKey    string          `json:"dedupe_key"`
	Status       string          `json:"status"`
	SkipReason   string          `json:"skip_reason,omitempty"`
	Channel      string          `json:"channel"`
	Recipients   json.RawMessage `json:"recipients"`
	Payload      json.RawMessage `json:"payload"`
	ErrorMessage string          `json:"error_message,omitempty"`
	CreatedAt    string          `json:"created_at"`
	SentAt       string          `json:"sent_at,omitempty"`
}

func alertFiringToResponse(row db.GratiaAlertFiring) alertFiringResponse {
	out := alertFiringResponse{
		ID:           row.ID.String(),
		Kind:         row.Kind,
		Severity:     row.Severity,
		ResourceType: row.ResourceType,
		ResourceID:   row.ResourceID,
		DedupeKey:    row.DedupeKey,
		Status:       row.Status,
		SkipReason:   row.SkipReason,
		Channel:      row.Channel,
		Recipients:   emptyJSONB(row.Recipients),
		Payload:      emptyJSONB(row.Payload),
		ErrorMessage: row.ErrorMessage,
		CreatedAt:    row.CreatedAt.Time.UTC().Format(time.RFC3339),
	}
	if row.SentAt.Valid {
		out.SentAt = row.SentAt.Time.UTC().Format(time.RFC3339)
	}
	return out
}

// GetAlertsRules returns the fixed system alert rules catalog with current
// (resolved) config + defaults. Read-only view of toggles (PLAN_ALERTS D2/D5).
func GetAlertsRules(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	row, err := queries.GetAppSettings(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/alerts_rules", err)
		return
	}
	rules := make([]map[string]any, 0, len(alerts.SystemRules))
	for _, def := range alerts.SystemRules {
		cfg := alerts.ResolveRuleConfig(row.AlertRules, def.Kind, &def)
		rules = append(rules, map[string]any{
			"kind":        def.Kind,
			"label_key":   def.LabelKey,
			"desc_key":    def.DescKey,
			"enabled":     cfg.Enabled,
			"window_min":  cfg.WindowMin,
			"threshold":   cfg.Threshold,
			"severity":    cfg.Severity,
			"defaults": map[string]any{
				"enabled":    false,
				"window_min": def.WindowMin,
				"threshold":  def.Threshold,
				"severity":   def.Severity,
			},
		})
	}
	// Raw stored overrides (what the UI edits) so the client can submit PATCH.
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"rules":  rules,
		"stored": alerts.RawRulesJSON(row.AlertRules),
	})
}

// GetAlertsStatus returns SMTP configured flag + 24h firing counts.
func GetAlertsStatus(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	row, err := queries.GetAppSettings(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/alerts_status", err)
		return
	}
	since := time.Now().UTC().Add(-24 * time.Hour)
	counts, err := queries.CountAlertFiringsByStatusSince(r.Context(), pgtype.Timestamptz{Time: since, Valid: true})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/alerts_status", err)
		return
	}
	byStatus := map[string]int64{}
	var total int64
	for _, c := range counts {
		byStatus[c.Status] = c.N
		total += c.N
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"smtp_configured": alerts.SMTPConfigured(row.SmtpHost, row.SmtpFrom),
		"has_smtp_password": len(row.SmtpPasswordEnc) > 0,
		"token_quota_warn_percent": func() int32 {
			if row.TokenQuotaWarnPercent > 0 {
				return row.TokenQuotaWarnPercent
			}
			return 80
		}(),
		"firings_24h":       total,
		"firings_by_status": byStatus,
	})
}

// ListAlertFirings lists recent firings (settings.read / admin).
func ListAlertFirings(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	limit := int32(50)
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	offset := int32(0)
	if v := strings.TrimSpace(r.URL.Query().Get("offset")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = int32(n)
		}
	}
	var kind, status, resourceType pgtype.Text
	if v := strings.TrimSpace(r.URL.Query().Get("kind")); v != "" {
		kind = pgtype.Text{String: v, Valid: true}
	}
	if v := strings.TrimSpace(r.URL.Query().Get("status")); v != "" {
		status = pgtype.Text{String: v, Valid: true}
	}
	if v := strings.TrimSpace(r.URL.Query().Get("resource_type")); v != "" {
		resourceType = pgtype.Text{String: v, Valid: true}
	}
	var since pgtype.Timestamptz
	if v := strings.TrimSpace(r.URL.Query().Get("since")); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			since = pgtype.Timestamptz{Time: t.UTC(), Valid: true}
		}
	}

	rows, err := queries.ListAlertFirings(r.Context(), db.ListAlertFiringsParams{
		Limit:        limit,
		Offset:       offset,
		Kind:         kind,
		Status:       status,
		ResourceType: resourceType,
		Since:        since,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/alerts_list", err)
		return
	}
	total, err := queries.CountAlertFirings(r.Context(), db.CountAlertFiringsParams{
		Kind:         kind,
		Status:       status,
		ResourceType: resourceType,
		Since:        since,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/alerts_count", err)
		return
	}
	items := make([]alertFiringResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, alertFiringToResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// GetAlertFiring returns one firing.
func GetAlertFiring(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetAlertFiringByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "firing not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, alertFiringToResponse(row))
}

// ListAlertFiringsForResource lists firings for a resource (e.g. eval_run).
func ListAlertFiringsForResource(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	rt := strings.TrimSpace(chi.URLParam(r, "resourceType"))
	rid := strings.TrimSpace(chi.URLParam(r, "resourceId"))
	if rt == "" || rid == "" {
		httpx.WriteError(w, http.StatusBadRequest, "resource required")
		return
	}
	limit := int32(20)
	rows, err := queries.ListAlertFiringsForResource(r.Context(), db.ListAlertFiringsForResourceParams{
		ResourceType: rt,
		ResourceID:   rid,
		Limit:        limit,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/alerts_resource", err)
		return
	}
	items := make([]alertFiringResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, alertFiringToResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

const bulkAlertFiringsMaxIDs = 200

// BulkDeleteAlertFirings deletes firings by id (settings.manage).
func BulkDeleteAlertFirings(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(body.IDs) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "ids required")
		return
	}
	if len(body.IDs) > bulkAlertFiringsMaxIDs {
		httpx.WriteError(w, http.StatusBadRequest, "too many ids (max 200)")
		return
	}
	ids := make([]uuid.UUID, 0, len(body.IDs))
	seen := map[uuid.UUID]struct{}{}
	for _, s := range body.IDs {
		id, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid id")
			return
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	n, err := queries.DeleteAlertFiringsByIDs(r.Context(), ids)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/alerts_bulk_delete", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"requested": len(ids),
		"deleted":   int(n),
	})
}

// PostAlertChannelTest sends a test SMTP email.
func PostAlertChannelTest(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	var body struct {
		To string `json:"to"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := (alerts.Service{Q: queries}).TestChannel(r.Context(), body.To); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}
