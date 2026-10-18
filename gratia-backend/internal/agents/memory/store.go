package memory

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// Store loads and appends chat turns for agent graphs.
type Store interface {
	GetMessages(ctx context.Context, sessionID uuid.UUID, limit int32) ([]*schema.Message, error)
	Append(ctx context.Context, sessionID uuid.UUID, msg *schema.Message) error
}
