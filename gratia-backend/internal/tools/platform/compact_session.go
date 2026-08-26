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
	msgs, err := store.GetMessages(ctx, sid, 500)
	if err != nil {
		return "", fmt.Errorf("load messages: %w", err)
	}
	if len(msgs) <= keep {
		return encodeJSON(map[string]any{
			"ok":           true,
			"compacted":    false,
			"messageCount": len(msgs),
			"keepRecent":   keep,
			"note":         "session already within keep_recent_messages; no summary appended",
		})
	}
	pol := &contextpolicy.Policy{
		SummarizeWhenMessagesGt: 1,
		KeepRecentMessages:      keep,
	}
	compacted := contextpolicy.ApplyHistory(msgs, pol)
	if len(compacted) == 0 || compacted[0] == nil {
		return "", fmt.Errorf("compact produced empty summary")
	}
	if err := store.Append(ctx, sid, compacted[0]); err != nil {
		return "", fmt.Errorf("append summary: %w", err)
	}
	audit.Record(ctx, q, audit.Event{
		Action:       "compact",
		ResourceType: "chat_session",
		ResourceID:   sid.String(),
		Summary:      fmt.Sprintf("compacted session (%d messages → keep %d + summary)", len(msgs), keep),
	})
	return encodeJSON(map[string]any{
		"ok":           true,
		"compacted":    true,
		"messageCount": len(msgs),
		"keepRecent":   keep,
		"summary":      compacted[0].Content,
		"note":         "summary appended as system message; full history retained in DB",
	})
}
