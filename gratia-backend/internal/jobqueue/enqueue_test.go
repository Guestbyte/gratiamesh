package jobqueue

import (
	"context"
	"os"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

const dedupeTestKind = "DedupeTestJob"

func jobqueueTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia"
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

func TestEnqueueDedupeSkipsDuplicate(t *testing.T) {
	pool := jobqueueTestPool(t)
	q := db.New(pool)
	ctx := context.Background()

	key := "webhook:" + uuid.New().String()
	args := map[string]string{"delivery_id": uuid.New().String()}
	future := time.Now().Add(1 * time.Hour) // keep pending out of runner's way

	first, err := EnqueueReturningWithOpts(ctx, q, dedupeTestKind, args, 3,
		EnqueueOpts{At: future, DedupeKey: key})
	require.NoError(t, err)
	require.NotZero(t, first.ID, "first enqueue should insert a row")

	second, err := EnqueueReturningWithOpts(ctx, q, dedupeTestKind, args, 3,
		EnqueueOpts{At: future, DedupeKey: key})
	require.NoError(t, err, "dedupe hit should NOT be an error")
	require.Zero(t, second.ID, "dedupe hit should return zero id (no-op)")

	var n int64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM gratia.background_jobs
		WHERE kind = $1 AND dedupe_key = $2 AND status IN ('pending','running')`,
		dedupeTestKind, key).Scan(&n))
	require.Equal(t, int64(1), n)
}

func TestEnqueueDedupeAllowsAfterCompletion(t *testing.T) {
	pool := jobqueueTestPool(t)
	q := db.New(pool)
	ctx := context.Background()

	key := "s3:" + uuid.New().String() + ":list"
	args := map[string]string{"knowledge_id": uuid.New().String()}
	future := time.Now().Add(1 * time.Hour)

	first, err := EnqueueReturningWithOpts(ctx, q, dedupeTestKind, args, 3,
		EnqueueOpts{At: future, DedupeKey: key})
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `UPDATE gratia.background_jobs SET status = 'completed' WHERE id = $1`, first.ID)
	require.NoError(t, err)

	second, err := EnqueueReturningWithOpts(ctx, q, dedupeTestKind, args, 3,
		EnqueueOpts{At: future, DedupeKey: key})
	require.NoError(t, err)
	require.NotZero(t, second.ID, "re-enqueue after completion should insert a new row")
}

func TestEnqueueNoDedupeKeyKeepsLegacyBehavior(t *testing.T) {
	pool := jobqueueTestPool(t)
	q := db.New(pool)
	ctx := context.Background()

	args := map[string]string{"a": "1"}
	future := time.Now().Add(1 * time.Hour)

	first, err := EnqueueReturningWithOpts(ctx, q, dedupeTestKind, args, 3, EnqueueOpts{At: future})
	require.NoError(t, err)
	second, err := EnqueueReturningWithOpts(ctx, q, dedupeTestKind, args, 3, EnqueueOpts{At: future})
	require.NoError(t, err)
	require.NotEqual(t, first.ID, second.ID, "no dedupe_key → both inserted")
}

func TestEnqueueDedupeConcurrent(t *testing.T) {
	pool := jobqueueTestPool(t)
	q := db.New(pool)
	ctx := context.Background()

	key := "extract:" + uuid.New().String() + ":" + uuid.New().String()
	args := map[string]string{"chunk_id": uuid.New().String()}
	future := time.Now().Add(1 * time.Hour)

	for i := 0; i < 10; i++ {
		_, err := EnqueueReturningWithOpts(ctx, q, dedupeTestKind, args, 3,
			EnqueueOpts{At: future, DedupeKey: key})
		require.NoError(t, err)
	}

	var n int64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM gratia.background_jobs
		WHERE kind = $1 AND dedupe_key = $2 AND status IN ('pending','running')`,
		dedupeTestKind, key).Scan(&n))
	require.Equal(t, int64(1), n, "same-key enqueues must collapse to one row")
}
