package memory

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/chatmedia"
	"gratia/internal/db"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type PostgresMessageStore struct {
	queries *db.Queries
}

func NewPostgresMessageStore(queries *db.Queries) *PostgresMessageStore {
	return &PostgresMessageStore{queries: queries}
}

func (s *PostgresMessageStore) Append(ctx context.Context, sessionID uuid.UUID, msg *schema.Message) error {
	lastOrd, err := s.queries.GetLastOrdForSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("get last ord: %w", err)
	}

	var nextOrd int32
	switch v := lastOrd.(type) {
	case int32:
		nextOrd = v + 1
	case int64:
		nextOrd = int32(v) + 1
	case int:
		nextOrd = int32(v) + 1
	default:
		nextOrd = 1
	}

	_, err = s.queries.InsertChatMessage(ctx, db.InsertChatMessageParams{
		SessionID: sessionID,
		Ord:       nextOrd,
		Role:      string(msg.Role),
		Content:   msg.Content,
	})
	if err != nil {
		return fmt.Errorf("insert message: %w", err)
	}

	return nil
}

func (s *PostgresMessageStore) GetMessages(ctx context.Context, sessionID uuid.UUID, limit int32) ([]*schema.Message, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.queries.ListChatMessagesForModel(ctx, db.ListChatMessagesForModelParams{
		SessionID: sessionID,
		Limit:     limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list messages for model: %w", err)
	}

	msgs := make([]*schema.Message, 0, len(rows))
	for _, r := range rows {
		msg := chatmedia.EnrichEinoMessage(ctx, s.queries, r)
		// Skip blank assistant turns (failed upstream completions that were
		// persisted before we guarded Append) — they poison subsequent tool calls.
		if msg != nil && msg.Role == schema.Assistant &&
			strings.TrimSpace(msg.Content) == "" && len(msg.ToolCalls) == 0 {
			continue
		}
		msgs = append(msgs, msg)
	}
	return msgs, nil
}
