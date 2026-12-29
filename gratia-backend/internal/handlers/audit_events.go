package handlers

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/jackc/pgx/v5/pgtype"
)

// ListAuditEvents returns recent platform audit rows for operators with audit.read.
func ListAuditEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			httpx.WriteError(w, http.StatusBadRequest, "limit must be 1..200")
			return
		}
		limit = n
	}
	queries := db.New(db.Pool)
	rows, err := queries.ListAuditEvents(r.Context(), db.ListAuditEventsParams{
		ResourceType: textOrEmpty(q.Get("resource_type")),
		ResourceID:   textOrEmpty(q.Get("resource_id")),
		Action:       textOrEmpty(q.Get("action")),
		ActorEmail:   textOrEmpty(q.Get("actor_email")),
		RowLimit:     int32(limit),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/audit", err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := map[string]any{
			"id":           row.ID.String(),
			"action":       row.Action,
			"resourceType": row.ResourceType,
			"createdAt":    row.CreatedAt,
		}
		if row.ActorEmail.Valid {
			item["actorEmail"] = row.ActorEmail.String
		}
		if row.ResourceID.Valid {
			item["resourceId"] = row.ResourceID.String
		}
		if row.ResourceName.Valid {
			item["resourceName"] = row.ResourceName.String
		}
		if row.Summary.Valid {
			item["summary"] = row.Summary.String
		}
		if mode := auditSandboxNetworkMode(row); mode != "" {
			item["network_mode"] = mode
		}
		out = append(out, item)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

// ExportAuditEvents downloads the same rows as the list, as CSV or NDJSON.
func ExportAuditEvents(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "csv" && format != "ndjson" {
		httpx.WriteError(w, http.StatusBadRequest, "format must be csv or ndjson")
		return
	}
	limit := 5000
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 5000 {
			httpx.WriteError(w, http.StatusBadRequest, "limit must be 1..5000")
			return
		}
		limit = n
	}
	q := r.URL.Query()
	rows, err := db.New(db.Pool).ListAuditEvents(r.Context(), db.ListAuditEventsParams{
		ResourceType: textOrEmpty(q.Get("resource_type")),
		ResourceID:   textOrEmpty(q.Get("resource_id")),
		Action:       textOrEmpty(q.Get("action")),
		ActorEmail:   textOrEmpty(q.Get("actor_email")),
		RowLimit:     int32(limit),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/audit", err)
		return
	}
	filename := "audit-events." + format
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"id", "created_at", "action", "resource_type", "resource_id", "resource_name", "actor_email", "summary"})
		for _, row := range rows {
			_ = cw.Write([]string{
				row.ID.String(),
				formatAuditTime(row.CreatedAt),
				row.Action,
				row.ResourceType,
				textValue(row.ResourceID),
				textValue(row.ResourceName),
				textValue(row.ActorEmail),
				textValue(row.Summary),
			})
		}
		cw.Flush()
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	enc := json.NewEncoder(w)
	for _, row := range rows {
		item := map[string]string{
			"id":            row.ID.String(),
			"created_at":    formatAuditTime(row.CreatedAt),
			"action":        row.Action,
			"resource_type": row.ResourceType,
			"resource_id":   textValue(row.ResourceID),
			"resource_name": textValue(row.ResourceName),
			"actor_email":   textValue(row.ActorEmail),
			"summary":       textValue(row.Summary),
		}
		if mode := auditSandboxNetworkMode(row); mode != "" {
			item["network_mode"] = mode
		}
		_ = enc.Encode(item)
	}
}

func formatAuditTime(ts pgtype.Timestamptz) string {
	if !ts.Valid {
		return ""
	}
	return ts.Time.UTC().Format(time.RFC3339)
}

func textValue(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

func textOrEmpty(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func auditSandboxNetworkMode(row db.GratiaAuditEvent) string {
	if row.Action != "agent_sandbox.session_created" {
		return ""
	}
	var detail struct {
		NetworkMode string `json:"network_mode"`
	}
	_ = json.Unmarshal(row.Detail, &detail)
	return detail.NetworkMode
}
