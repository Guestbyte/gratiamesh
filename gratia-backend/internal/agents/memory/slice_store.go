package memory

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// SliceMessageStore returns a fixed message list (used by chain steps).
type SliceMessageStore struct {
	msgs []*schema.Message
}

func NewSliceMessageStore(msgs []*schema.Message) *SliceMessageStore {
	cp := make([]*schema.Message, len(msgs))
	copy(cp, msgs)
	return &SliceMessageStore{msgs: cp}
}

func (s *SliceMessageStore) GetMessages(_ context.Context, _ uuid.UUID, limit int32) ([]*schema.Message, error) {
	if limit <= 0 || int(limit) >= len(s.msgs) {
		return s.msgs, nil
	}
	start := len(s.msgs) - int(limit)
	if start < 0 {
		start = 0
	}
	out := make([]*schema.Message, len(s.msgs)-start)
	copy(out, s.msgs[start:])
	return out, nil
}

func (s *SliceMessageStore) Append(_ context.Context, _ uuid.UUID, msg *schema.Message) error {
	s.msgs = append(s.msgs, msg)
	return nil
}
