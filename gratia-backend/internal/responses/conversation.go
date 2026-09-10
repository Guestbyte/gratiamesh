package responses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrConversationNotFound = errors.New("conversation not found")

// CreateConversation inserts conv_* row.
func CreateConversation(ctx context.Context, q *db.Queries, userID uuid.UUID, agentID uuid.NullUUID, metadata []byte) (db.GratiaConversation, error) {
	if len(metadata) == 0 {
		metadata = []byte("{}")
	}
	return q.InsertConversation(ctx, db.InsertConversationParams{
		PublicID: NewPublicConversationID(),
		UserID:   userID,
		AgentID:  agentID,
		Metadata: metadata,
	})
}

// GetConversationForUser loads a conversation owned by user.
func GetConversationForUser(ctx context.Context, q *db.Queries, publicID string, userID uuid.UUID) (db.GratiaConversation, error) {
	c, err := q.GetConversationByPublicIDForUser(ctx, db.GetConversationByPublicIDForUserParams{
		PublicID: publicID,
		UserID:   userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaConversation{}, ErrConversationNotFound
		}
		return db.GratiaConversation{}, err
	}
	return c, nil
}

// AppendConversationItem adds an item to a conversation thread.
func AppendConversationItem(ctx context.Context, q *db.Queries, conversationID uuid.UUID, itemJSON []byte, responseID uuid.NullUUID) error {
	seq, err := q.NextConversationItemSeq(ctx, conversationID)
	if err != nil {
		return fmt.Errorf("conversation seq: %w", err)
	}
	_, err = q.InsertConversationItem(ctx, db.InsertConversationItemParams{
		ConversationID: conversationID,
		ItemJSON:       itemJSON,
		ResponseID:     responseID,
		Seq:            seq,
	})
	if err != nil {
		return err
	}
	return q.TouchConversationUpdatedAt(ctx, conversationID)
}

// ConversationToJSON builds GET /v1/conversations/{id} payload.
func ConversationToJSON(c db.GratiaConversation, itemCount int) ([]byte, error) {
	var meta any
	_ = json.Unmarshal(c.Metadata, &meta)
	obj := map[string]any{
		"id":         c.PublicID,
		"object":     "conversation",
		"metadata":   meta,
		"item_count": itemCount,
	}
	if c.CreatedAt.Valid {
		obj["created_at"] = c.CreatedAt.Time.Unix()
	}
	if c.UpdatedAt.Valid {
		obj["updated_at"] = c.UpdatedAt.Time.Unix()
	}
	return json.Marshal(obj)
}
