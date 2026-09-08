package knowledgesvc_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/jobs"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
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

func TestReconcileIngestJobsWithTerminalDocuments(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()

	var knowledgeID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge (name, slug, source_type, status)
VALUES ('orphan-ingest-test', 'orphan-ingest-test', 'files', 'ready')
RETURNING id`).Scan(&knowledgeID))
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, knowledgeID)
	})

	var docID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status)
VALUES ($1, 'page.html', 'ready')
RETURNING id`, knowledgeID).Scan(&docID))

	args, err := json.Marshal(map[string]string{"document_id": docID.String()})
	require.NoError(t, err)

	var jobID int64
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.background_jobs (kind, args, status, started_at, worker_id, heartbeat_at, attempts, max_attempts)
VALUES ('IngestKnowledgeDocumentJob', $1, 'running', now(), 'dead-worker', now(), 1, 5)
RETURNING id`, args).Scan(&jobID))
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_jobs WHERE id = $1`, jobID)
	})

	n, err := knowledgesvc.ReconcileIngestJobsWithTerminalDocuments(ctx, q, knowledgeID)
	require.NoError(t, err)
	require.Equal(t, int64(1), n)

	pending, err := q.CountPendingIngestJobsForKnowledge(ctx, knowledgeID)
	require.NoError(t, err)
	require.Equal(t, int64(0), pending)

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM gratia.background_jobs WHERE id = $1`, jobID).Scan(&status))
	require.Equal(t, "completed", status)
}

func TestCountPendingIngestIgnoresRunningWhenDocReady(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()

	var knowledgeID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge (name, slug, source_type, status)
VALUES ('count-ingest-test', 'count-ingest-test', 'files', 'ready')
RETURNING id`).Scan(&knowledgeID))
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, knowledgeID)
	})

	var docID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status)
VALUES ($1, 'a.html', 'ready')
RETURNING id`, knowledgeID).Scan(&docID))

	args, _ := json.Marshal(map[string]string{"document_id": docID.String()})
	var jobID int64
	require.NoError(t, pool.QueryRow(ctx, `
INSERT INTO gratia.background_jobs (kind, args, status, attempts, max_attempts)
VALUES ($1, $2, 'running', 1, 5)
RETURNING id`, jobs.KindIngestKnowledgeDocument, args).Scan(&jobID))
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_jobs WHERE id = $1`, jobID)
	})

	pending, err := q.CountPendingIngestJobsForKnowledge(ctx, knowledgeID)
	require.NoError(t, err)
	require.Equal(t, int64(0), pending)
}
