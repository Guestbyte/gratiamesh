package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/agents/memory"
	"gratia/internal/audit"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func init() {
	register("sessions.compact", actionCompactSession)
}

func actionCompactSession(ctx context.Context, q *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, q); err != nil {
		return "", err
	}
	var p struct {
		SessionID  string `json:"session_id"`
		Confirm    bool   `json:"confirm"`
		KeepRecent *int   `json:"keep_recent_messages"`
	}
	if err := json.Unmarshal(emptyArgs(args), &p); err != nil {
		return "", err
	}
	if err := requireConfirm(p.Confirm, "sessions.compact"); err != nil {
		return "", err
	}
	sid, err := uuid.Parse(strings.TrimSpace(p.SessionID))
	if err != nil {
		return "", fmt.Errorf("session_id: %w", err)
	}
	if _, err := q.GetChatSessionByID(ctx, sid); err != nil {
		return "", fmt.Errorf("session not found: %w", err)
	}
	keep := 12
	if p.KeepRecent != nil && *p.KeepRecent > 0 {
		keep = *p.KeepRecent
	}
	store := memory.NewPostgresMessageStore(q)
	res, err := contextpolicy.CompactSession(ctx, store, sid, keep)
	if err != nil {
		return "", err
	}
	if res.Compacted {
		audit.Record(ctx, q, audit.Event{
			Action:       "compact",
			ResourceType: "chat_session",
			ResourceID:   sid.String(),
			Summary:      fmt.Sprintf("compacted session (%d messages → keep %d + summary)", res.MessageCount, keep),
		})
	}
	note := "session already within keep_recent_messages; no summary appended"
	if res.Compacted {
		note = ""
	}
	return encodeJSON(map[string]any{
		"ok":           true,
		"compacted":    res.Compacted,
		"messageCount": res.MessageCount,
		"keepRecent":   res.KeepRecent,
		"note":         note,
	})
}
