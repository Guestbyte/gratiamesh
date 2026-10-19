package handlers

import (
	"net/http"
	"strconv"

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
		out = append(out, item)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func textOrEmpty(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}
