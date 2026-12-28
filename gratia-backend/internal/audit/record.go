// Package audit records platform mutation events for admin accountability.
package audit

import (
	"context"
	"encoding/json"
	"log"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Event is a best-effort audit row (failures are logged, never returned to callers).
type Event struct {
	Action       string
	ResourceType string
	ResourceID   string
	ResourceName string
	Summary      string
	Detail       map[string]interface{}
	// SkipOutbound skips EmitAuditRecorded (e.g. rbac.denied uses EventRbacDenied).
	SkipOutbound bool
}

// Record inserts an audit event using the authenticated user from ctx when present.
// RecordRequired inserts an audit event and returns any error so critical actions can fail closed.
func RecordRequired(ctx context.Context, q *db.Queries, ev Event) error {
	if q == nil || ev.Action == "" || ev.ResourceType == "" {
		return nil
	}
	params := buildAuditParams(ctx, q, ev)
	row, err := q.InsertAuditEvent(ctx, params)
	if err != nil {
		return err
	}
	if !ev.SkipOutbound {
		webhooks.EmitAuditRecorded(ctx, row.ID, ev.Action, ev.ResourceType, ev.ResourceID, ev.ResourceName, ev.Summary)
	}
	return nil
}

func buildAuditParams(ctx context.Context, q *db.Queries, ev Event) db.InsertAuditEventParams {
	params := db.InsertAuditEventParams{
		Action:       ev.Action,
		ResourceType: ev.ResourceType,
	}
	if ev.ResourceID != "" {
		params.ResourceID = pgtype.Text{String: ev.ResourceID, Valid: true}
	}
	if ev.ResourceName != "" {
		params.ResourceName = pgtype.Text{String: ev.ResourceName, Valid: true}
	}
	if ev.Summary != "" {
		params.Summary = pgtype.Text{String: ev.Summary, Valid: true}
	}
	if ev.Detail != nil {
		if b, err := json.Marshal(ev.Detail); err == nil {
			params.Detail = b
		}
	}
	if uid, err := auth.CurrentUserID(ctx); err == nil {
		if id, perr := uuid.Parse(uid); perr == nil {
			params.ActorUserID = uuid.NullUUID{UUID: id, Valid: true}
			if user, gerr := q.GetUserByID(ctx, id); gerr == nil {
				params.ActorEmail = pgtype.Text{String: user.Email, Valid: true}
			}
		}
	}
	return params
}

// Record inserts an audit event using the authenticated user from ctx when present.
func Record(ctx context.Context, q *db.Queries, ev Event) {
	if err := RecordRequired(ctx, q, ev); err != nil {
		log.Printf("audit: insert failed action=%s resource=%s/%s: %v", ev.Action, ev.ResourceType, ev.ResourceID, err)
	}
}

