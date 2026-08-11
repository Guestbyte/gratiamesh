package knowledgesvc

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// knowledgeReindexLockKey maps a collection id to a pg_advisory_lock key.
func knowledgeReindexLockKey(id uuid.UUID) int64 {
	return int64(binary.BigEndian.Uint64(id[:8]))
}

// withKnowledgeReindexLock serializes full reindex for one collection across workers.
//
// IMPORTANT: pg_advisory_lock is session-scoped. Acquire + unlock MUST use the
// same *pgxpool.Conn; unlocking via Pool.Exec can hit another session and leave
// the lock held until that connection is closed (Air reload / pool churn),
// which surfaces as spurious "knowledge index already in progress" on ingest.
func withKnowledgeReindexLock(ctx context.Context, knowledgeID uuid.UUID, fn func() error) error {
	if db.Pool == nil {
		return fn()
	}
	return withKnowledgeReindexLockPool(ctx, db.Pool, knowledgeID, fn)
}

func withKnowledgeReindexLockPool(ctx context.Context, pool *pgxpool.Pool, knowledgeID uuid.UUID, fn func() error) error {
	key := knowledgeReindexLockKey(knowledgeID)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("reindex lock acquire conn: %w", err)
	}
	defer conn.Release()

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
