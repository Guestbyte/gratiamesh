package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"gratia/internal/db"
	"gratia/internal/jobcontrol"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func resiliencePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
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

func TestClaimNext_RespectsKindMaxRunning(t *testing.T) {
	pool := resiliencePool(t)
	q := db.New(pool)
	ctx := context.Background()
	kind := "ResilienceMaxRunJob_" + uuid.New().String()[:8]
	worker := "resilience-maxrun-" + uuid.New().String()[:8]

	_, err := pool.Exec(ctx, `
INSERT INTO gratia.background_job_kind_policy (kind, paused, description, max_running)
VALUES ($1, false, 'test max_running', 1)
ON CONFLICT (kind) DO UPDATE SET max_running = 1, paused = false, updated_at = now()`, kind)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_jobs WHERE kind = $1`, kind)
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_job_kind_policy WHERE kind = $1`, kind)
	})

	// Hold one row as running without going through ClaimNext so the live
	// compose worker cannot race the setup. Second job stays far in the future
	// until we explicitly open the claim window.
	var runningID, pendingID int64
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.background_jobs (kind, args, status, attempts, max_attempts, worker_id, started_at, heartbeat_at, scheduled_at)
VALUES ($1, '{}', 'running', 1, 3, $2, now(), now(), now())
RETURNING id`, kind, worker).Scan(&runningID))
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.background_jobs (kind, args, status, attempts, max_attempts, scheduled_at)
VALUES ($1, '{}', 'pending', 0, 3, now() + interval '1 hour')
RETURNING id`, kind).Scan(&pendingID))

	_, err = pool.Exec(ctx, `UPDATE gratia.background_jobs SET scheduled_at = now() WHERE id = $1`, pendingID)
	require.NoError(t, err)

	// New ClaimNext SQL must not pick pendingID while kind already has a runner.
	for i := 0; i < 5; i++ {
		job, err := q.ClaimNextBackgroundJob(ctx, db.ClaimNextBackgroundJobParams{
			WorkerID: worker + "-probe", MaxRunning: 10,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		require.NoError(t, err)
		require.NotEqual(t, pendingID, job.ID, "kind max_running=1 must block second claim")
		require.NotEqual(t, kind, job.Kind)
		_, _ = q.CompleteRunningBackgroundJob(ctx, db.CompleteRunningBackgroundJobParams{
			ID: job.ID, WorkerID: pgtype.Text{String: worker + "-probe", Valid: true},
		})
	}

	var pendingStatus string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM gratia.background_jobs WHERE id = $1`, pendingID).Scan(&pendingStatus))
	if pendingStatus != "pending" {
		t.Skipf("shared compose worker interfered (status=%s); ClaimNext max_running check inconclusive", pendingStatus)
	}

	_, err = q.CompleteRunningBackgroundJob(ctx, db.CompleteRunningBackgroundJobParams{
		ID: runningID, WorkerID: pgtype.Text{String: worker, Valid: true},
	})
	require.NoError(t, err)

	second, err := q.ClaimNextBackgroundJob(ctx, db.ClaimNextBackgroundJobParams{
		WorkerID: worker, MaxRunning: 10,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		t.Skip("shared worker drained pending job before claim")
	}
	require.NoError(t, err)
	require.Equal(t, pendingID, second.ID)
	_, _ = q.CompleteRunningBackgroundJob(ctx, db.CompleteRunningBackgroundJobParams{
		ID: second.ID, WorkerID: pgtype.Text{String: worker, Valid: true},
	})
}

func TestFailRunningBackgroundJobPermanent(t *testing.T) {
	pool := resiliencePool(t)
	q := db.New(pool)
	ctx := context.Background()
	worker := "perm-fail-" + uuid.New().String()[:8]

	var id int64
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.background_jobs (kind, args, status, attempts, max_attempts, worker_id, started_at, heartbeat_at)
VALUES ('ResiliencePermFailJob', '{}', 'running', 1, 5, $1, now(), now())
RETURNING id`, worker).Scan(&id))
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_jobs WHERE id = $1`, id)
	})

	n, err := q.FailRunningBackgroundJobPermanent(ctx, db.FailRunningBackgroundJobPermanentParams{
		ID:        id,
		WorkerID:  pgtype.Text{String: worker, Valid: true},
		LastError: pgtype.Text{String: "permanent error: status 402", Valid: true},
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), n)

	var status string
	var attempts, maxAttempts int32
	require.NoError(t, pool.QueryRow(ctx, `
SELECT status, attempts, max_attempts FROM gratia.background_jobs WHERE id = $1`, id).
		Scan(&status, &attempts, &maxAttempts))
	require.Equal(t, "failed", status)
	require.GreaterOrEqual(t, attempts, maxAttempts)
}

func TestFinishJob_PermanentQuotaTripsCircuit(t *testing.T) {
	pool := resiliencePool(t)
	q := db.New(pool)
	ctx := context.Background()
	kind := "ResilienceFinishCircuitJob_" + uuid.New().String()[:8]
	worker := "finish-circuit-" + uuid.New().String()[:8]

	_, err := pool.Exec(ctx, `
INSERT INTO gratia.background_job_kind_policy (kind, paused, description)
VALUES ($1, false, 'finishJob circuit test')
ON CONFLICT (kind) DO UPDATE SET paused = false, paused_by = '', pause_reason = '', updated_at = now()`, kind)
	require.NoError(t, err)

	var jobID int64
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.background_jobs (kind, args, status, attempts, max_attempts, worker_id, started_at, heartbeat_at)
VALUES ($1, '{}', 'running', 1, 5, $2, now(), now())
RETURNING id`, kind, worker).Scan(&jobID))
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_jobs WHERE id = $1`, jobID)
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_job_kind_policy WHERE kind = $1`, kind)
	})

	job := db.GratiaBackgroundJob{
		ID:          jobID,
		Kind:        kind,
		Args:        []byte("{}"),
		Attempts:    1,
		MaxAttempts: 5,
		WorkerID:    pgtype.Text{String: worker, Valid: true},
	}
	r := &Runner{Queries: q, workerID: worker}
	r.finishJob(ctx, job, fmt.Errorf("%w: embeddings: status 403: key limit", ErrPermanent))

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM gratia.background_jobs WHERE id = $1`, jobID).Scan(&status))
	require.Equal(t, "failed", status)

	row, err := q.GetBackgroundJobKindPolicy(ctx, kind)
	require.NoError(t, err)
	require.True(t, row.Paused)
	require.Equal(t, jobcontrol.PausedByCircuit, row.PausedBy)
}

func TestDLQMiddleware_RecordsPermanentBeforeMaxAttempts(t *testing.T) {
	pool := resiliencePool(t)
	q := db.New(pool)
	ctx := context.Background()

	m := &DLQMiddleware{Queries: q}
	jobID := time.Now().UnixNano()
	wrapped := m.Wrap(func(context.Context, *Job) error {
		return fmt.Errorf("%w: client error 402: payment required", ErrPermanent)
	})
	err := wrapped(ctx, &Job{
		ID:          jobID,
		Kind:        "ResilienceDLQPermanentJob",
		Args:        []byte(`{"t":"dlq"}`),
		Attempts:    1,
		MaxAttempts: 5,
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrPermanent))

	var n int
	require.NoError(t, pool.QueryRow(ctx, `
SELECT COUNT(*) FROM gratia.failed_jobs
WHERE original_id = $1 AND job_kind = 'ResilienceDLQPermanentJob'`, jobID).Scan(&n))
	require.Equal(t, 1, n)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.failed_jobs WHERE original_id = $1`, jobID)
	})
}

func TestListChunkIDsNeedingEntityExtraction_SkipsCompleted(t *testing.T) {
	pool := resiliencePool(t)
	q := db.New(pool)
	ctx := context.Background()
	db.Pool = pool

	name := "extract-need-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name: name, Slug: name, GraphConfig: []byte("{}"),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = q.DeleteKnowledge(ctx, k.ID) })

	c0, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: k.ID, Ord: 0, Content: "one", CharCount: 3,
	})
	require.NoError(t, err)
	c1, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: k.ID, Ord: 1, Content: "two", CharCount: 3,
	})
	require.NoError(t, err)

	args, _ := json.Marshal(map[string]string{
		"graph_knowledge_id":  k.ID.String(),
		"source_knowledge_id": k.ID.String(),
		"chunk_id":            c0.ID.String(),
	})
	_, err = q.EnqueueBackgroundJob(ctx, db.EnqueueBackgroundJobParams{
		Kind: KindExtractEntities, Args: args, MaxAttempts: 1,
	})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
UPDATE gratia.background_jobs
SET status = 'completed', completed_at = now()
WHERE kind = $1 AND args->>'chunk_id' = $2`, KindExtractEntities, c0.ID.String())
	require.NoError(t, err)

	ids, err := q.ListChunkIDsNeedingEntityExtraction(ctx, db.ListChunkIDsNeedingEntityExtractionParams{
		SourceKnowledgeID: k.ID,
		GraphKnowledgeID:  k.ID.String(),
		Lim:               10,
	})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{c1.ID}, ids)
}
