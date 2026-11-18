package knowledgesvc_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestKnowledgeReindexAdvisoryLock_ReleasesAcrossPool(t *testing.T) {
	pool := testPool(t)
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })

	id := uuid.New()
	// Acquire+release many times — unlock must stay on the dedicated session.
	for i := 0; i < 8; i++ {
		err := knowledgesvc.WithKnowledgeReindexLockForTest(context.Background(), id, func() error {
			return nil
		})
		require.NoError(t, err, "iteration %d", i)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = knowledgesvc.WithKnowledgeReindexLockForTest(context.Background(), id, func() error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started
	err := knowledgesvc.WithKnowledgeReindexLockForTest(context.Background(), id, func() error { return nil })
	require.ErrorIs(t, err, knowledgesvc.ErrIndexInProgress)
	close(release)
	wg.Wait()
	require.NoError(t, knowledgesvc.WithKnowledgeReindexLockForTest(context.Background(), id, func() error { return nil }))
}

func TestKnowledgeReindexAdvisoryLock_DoesNotOccupyPoolSlot(t *testing.T) {
	url := db.DatabaseURL()
	cfg, err := pgxpool.ParseConfig(url)
	require.NoError(t, err)
	cfg.MaxConns = 1
	cfg.MinConns = 0
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Skipf("postgres not available: %v", err)
	}
	t.Cleanup(pool.Close)
	// NewWithConfig succeeds before auth; Ping is the real availability check.
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("postgres not available: %v", err)
	}

	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })

	id := uuid.New()
	started := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = knowledgesvc.WithKnowledgeReindexLockForTest(context.Background(), id, func() error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var one int
	require.NoError(t, pool.QueryRow(ctx, `SELECT 1`).Scan(&one),
		"pool MaxConns=1 must stay usable while advisory lock is held on dedicated conn")
	require.Equal(t, 1, one)

	err = knowledgesvc.WithKnowledgeReindexLockForTest(context.Background(), id, func() error { return nil })
	require.ErrorIs(t, err, knowledgesvc.ErrIndexInProgress)

	close(release)
	wg.Wait()
}

func TestKnowledgeReindexAdvisoryLock_UnlockAfterCancel(t *testing.T) {
	_ = testPool(t)
	id := uuid.New()

	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = knowledgesvc.WithKnowledgeReindexLockForTest(ctx, id, func() error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		})
	}()
	<-started
	cancel()
	wg.Wait()

	require.NoError(t, knowledgesvc.WithKnowledgeReindexLockForTest(context.Background(), id, func() error {
		return nil
	}))
}
