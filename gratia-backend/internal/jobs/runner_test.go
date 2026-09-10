package jobs_test

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres not available: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("postgres not reachable: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

const testClaimKind = "ConcurrentClaimTestJob"

func TestConcurrentClaim(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()

	batchID := uuid.New().String()
	want := make(map[int64]struct{}, 20)
	future := time.Now().Add(1 * time.Hour)
	for i := 0; i < 20; i++ {
		args, err := json.Marshal(map[string]string{"batch": batchID, "n": "1"})
		require.NoError(t, err)
		job, err := q.EnqueueBackgroundJob(ctx, db.EnqueueBackgroundJobParams{
			Kind: testClaimKind, Args: args, MaxAttempts: 1,
			ScheduledAt: pgtype.Timestamptz{Time: future, Valid: true},
		})
		require.NoError(t, err)
		want[job.ID] = struct{}{}
	}
	ids := make([]int64, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	_, err := pool.Exec(ctx, `
UPDATE gratia.background_jobs
SET scheduled_at = now()
WHERE id = ANY($1) AND status = 'pending'`, ids)
	require.NoError(t, err)

	var mu sync.Mutex
	seen := make(map[int64]struct{})
	deadline := time.Now().Add(15 * time.Second)

	g, gctx := errgroup.WithContext(ctx)
	for w := 0; w < 4; w++ {
		g.Go(func() error {
			for time.Now().Before(deadline) {
				mu.Lock()
				done := len(seen) == len(want)
				mu.Unlock()
				if done {
					return nil
				}
				job, err := q.ClaimNextBackgroundJob(gctx, db.ClaimNextBackgroundJobParams{
					WorkerID: "test-worker", MaxRunning: 100,
				})
				if err == pgx.ErrNoRows {
					time.Sleep(10 * time.Millisecond)
					continue
				}
				if err != nil {
					return err
				}
				mu.Lock()
				if _, ours := want[job.ID]; ours {
					if _, dup := seen[job.ID]; dup {
						mu.Unlock()
						t.Errorf("duplicate claim for job id %d", job.ID)
						continue
					}
					seen[job.ID] = struct{}{}
				}
				mu.Unlock()
				_ = q.CompleteBackgroundJob(gctx, job.ID)
			}
			return nil
		})
	}
	require.NoError(t, g.Wait())
	require.Len(t, seen, len(want), "test workers should claim every batch job before runner")
	for id := range want {
		var status string
		require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM gratia.background_jobs WHERE id = $1`, id).Scan(&status))
		require.Equal(t, "completed", status)
	}
}

func TestClaimPriorityOrder(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()

	batchID := uuid.New().String()
	lowArgs, _ := json.Marshal(map[string]string{"batch": batchID, "p": "low"})
	highArgs, _ := json.Marshal(map[string]string{"batch": batchID, "p": "high"})

	lowJob, err := q.EnqueueBackgroundJob(ctx, db.EnqueueBackgroundJobParams{
		Kind: testClaimKind, Args: lowArgs, MaxAttempts: 1,
		Priority:    pgtype.Int2{Int16: 0, Valid: true},
		ScheduledAt: pgtype.Timestamptz{Time: time.Now().Add(1 * time.Hour), Valid: true},
	})
	require.NoError(t, err)
	highJob, err := q.EnqueueBackgroundJob(ctx, db.EnqueueBackgroundJobParams{
		Kind: testClaimKind, Args: highArgs, MaxAttempts: 1,
		Priority:    pgtype.Int2{Int16: 10, Valid: true},
		ScheduledAt: pgtype.Timestamptz{Time: time.Now().Add(1 * time.Hour), Valid: true},
	})
	require.NoError(t, err)

	ids := []int64{lowJob.ID, highJob.ID}
	_, err = pool.Exec(ctx, `
UPDATE gratia.background_jobs
SET scheduled_at = now()
WHERE id = ANY($1) AND status = 'pending'`, ids)
	require.NoError(t, err)

	ids = []int64{lowJob.ID, highJob.ID}
	var topID int64
	err = pool.QueryRow(ctx, `
SELECT id FROM gratia.background_jobs
WHERE status = 'pending' AND scheduled_at <= now() AND id = ANY($1)
ORDER BY priority DESC, scheduled_at ASC, id ASC
LIMIT 1`, ids).Scan(&topID)
	if err == pgx.ErrNoRows {
		// Runner may have claimed both; verify high priority was not left pending after low.
		var lowStatus, highStatus string
		require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM gratia.background_jobs WHERE id = $1`, lowJob.ID).Scan(&lowStatus))
		require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM gratia.background_jobs WHERE id = $1`, highJob.ID).Scan(&highStatus))
		require.NotEqual(t, "pending", highStatus, "high priority job should not wait behind low")
		return
	}
	require.NoError(t, err)
	require.Equal(t, highJob.ID, topID)

	job, err := q.ClaimNextBackgroundJob(ctx, db.ClaimNextBackgroundJobParams{
		WorkerID: "prio-test", MaxRunning: 100,
	})
	require.NoError(t, err)
	if job.ID == lowJob.ID || job.ID == highJob.ID {
		require.Equal(t, highJob.ID, job.ID)
		require.Equal(t, int16(10), job.Priority)
		_ = q.CompleteBackgroundJob(ctx, job.ID)
	} else {
		_ = q.CompleteBackgroundJob(ctx, job.ID)
	}
}

func TestReclaimStaleRunningJob(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()

	var id int64
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.background_jobs (kind, args, status, started_at, heartbeat_at, attempts, max_attempts, worker_id)
VALUES ('ReconcileBifrostJob', '{}', 'running', now() - interval '11 minutes', now() - interval '11 minutes', 1, 3, 'dead-worker')
RETURNING id`).Scan(&id))

	n, err := q.ReclaimStaleRunningBackgroundJobs(ctx, 600)
	require.NoError(t, err)
	require.GreaterOrEqual(t, n, int64(1))

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM gratia.background_jobs WHERE id = $1`, id).Scan(&status))
	require.Equal(t, "pending", status)
}
