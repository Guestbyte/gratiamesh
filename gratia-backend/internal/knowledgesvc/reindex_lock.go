package knowledgesvc

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// knowledgeReindexLockKey maps a collection id to a pg_advisory_lock key.
func knowledgeReindexLockKey(id uuid.UUID) int64 {
	return int64(binary.BigEndian.Uint64(id[:8]))
}

// withKnowledgeReindexLock serializes full reindex for one collection across workers.
//
// IMPORTANT: pg_advisory_lock is session-scoped. Lock + unlock MUST use the same
// PostgreSQL session. We open a dedicated pgx.Conn (outside pgxpool) so the lock
// can stay held for the whole fn — including Bifrost EmbedBatch — without
// occupying a pool slot that chat/API need.
func withKnowledgeReindexLock(ctx context.Context, knowledgeID uuid.UUID, fn func() error) error {
	key := knowledgeReindexLockKey(knowledgeID)

	connectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(connectCtx, db.DatabaseURL())
	if err != nil {
		return fmt.Errorf("reindex lock connect: %w", err)
	}
	defer conn.Close(context.WithoutCancel(ctx))

	var acquired bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&acquired); err != nil {
		return fmt.Errorf("reindex lock: %w", err)
	}
	if !acquired {
		return ErrIndexInProgress
	}
	defer func() {
		unlockCtx := context.WithoutCancel(ctx)
		if _, err := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, key); err != nil {
			log.Printf("[reindex] advisory unlock failed knowledge=%s: %v", knowledgeID, err)
		}
	}()
	return fn()
}

// WithKnowledgeReindexLockForTest exposes the advisory lock for tests.
func WithKnowledgeReindexLockForTest(ctx context.Context, knowledgeID uuid.UUID, fn func() error) error {
	return withKnowledgeReindexLock(ctx, knowledgeID, fn)
}
