package knowledgesvc

import (
	"context"
	"encoding/binary"
	"fmt"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// knowledgeReindexLockKey maps a collection id to a pg_advisory_lock key.
func knowledgeReindexLockKey(id uuid.UUID) int64 {
	return int64(binary.BigEndian.Uint64(id[:8]))
}

// withKnowledgeReindexLock serializes full reindex for one collection across workers.
func withKnowledgeReindexLock(ctx context.Context, knowledgeID uuid.UUID, fn func() error) error {
	if db.Pool == nil {
		return fn()
	}
	key := knowledgeReindexLockKey(knowledgeID)
	var acquired bool
	if err := db.Pool.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&acquired); err != nil {
		return fmt.Errorf("reindex lock: %w", err)
	}
	if !acquired {
		return ErrIndexInProgress
	}
	defer func() {
		// Unlock must not depend on a cancelled request context.
		unlockCtx := context.WithoutCancel(ctx)
		_, _ = db.Pool.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, key)
	}()
	return fn()
}
