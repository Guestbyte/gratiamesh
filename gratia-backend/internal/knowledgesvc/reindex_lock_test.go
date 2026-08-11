package knowledgesvc_test

import (
	"context"
	"sync"
	"testing"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestKnowledgeReindexAdvisoryLock_ReleasesAcrossPool(t *testing.T) {
	pool := testPool(t)
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })

	id := uuid.New()
	// Acquire+release many times via the pool — previously unlock could hit a
	// different session and leave the lock stuck for subsequent acquires.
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
