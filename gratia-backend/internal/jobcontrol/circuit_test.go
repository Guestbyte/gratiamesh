package jobcontrol_test

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/jobcontrol"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func testPool(t *testing.T) *pgxpool.Pool {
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

func TestTripCircuit_PausesKind(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()
	kind := "CircuitUnitTestJob_" + uuid.New().String()[:8]

	require.NoError(t, jobcontrol.TripCircuit(ctx, q, kind, "embeddings: status 403: key limit"))

	row, err := q.GetBackgroundJobKindPolicy(ctx, kind)
	require.NoError(t, err)
	require.True(t, row.Paused)
	require.Equal(t, jobcontrol.PausedByCircuit, row.PausedBy)
	require.Contains(t, row.PauseReason, "403")

	paused, err := jobcontrol.IsKindPaused(ctx, q, kind)
	require.NoError(t, err)
	require.True(t, paused)

	// Idempotent: second trip keeps circuit (does not clear).
	require.NoError(t, jobcontrol.TripCircuit(ctx, q, kind, "other reason"))
	row2, err := q.GetBackgroundJobKindPolicy(ctx, kind)
	require.NoError(t, err)
	require.Equal(t, jobcontrol.PausedByCircuit, row2.PausedBy)
	require.Contains(t, row2.PauseReason, "403") // first reason kept

	_, err = jobcontrol.SetPaused(ctx, q, kind, false)
	require.NoError(t, err)
	row3, err := q.GetBackgroundJobKindPolicy(ctx, kind)
	require.NoError(t, err)
	require.False(t, row3.Paused)
	require.Equal(t, "", row3.PausedBy)
}

func TestTripCircuit_AdminPauseWins(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()
	kind := "CircuitAdminWinsJob_" + uuid.New().String()[:8]

	_, err := jobcontrol.SetPaused(ctx, q, kind, true)
	require.NoError(t, err)

	require.NoError(t, jobcontrol.TripCircuit(ctx, q, kind, "status 402 payment"))
	row, err := q.GetBackgroundJobKindPolicy(ctx, kind)
	require.NoError(t, err)
	require.True(t, row.Paused)
	require.Equal(t, jobcontrol.PausedByAdmin, row.PausedBy)
	require.NotContains(t, row.PauseReason, "402")

	_, _ = jobcontrol.SetPaused(ctx, q, kind, false)
}

func TestTripLLMKinds_PausesExtractAndDiscover(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()

	// Snapshot + restore so we do not leave the shared compose worker paused.
	exBefore, _ := q.GetBackgroundJobKindPolicy(ctx, "ExtractEntitiesJob")
	diBefore, _ := q.GetBackgroundJobKindPolicy(ctx, "DiscoverKnowledgeJob")
	t.Cleanup(func() {
		_, _ = q.UpsertBackgroundJobKindPolicy(ctx, db.UpsertBackgroundJobKindPolicyParams{
			Kind: "ExtractEntitiesJob", Paused: exBefore.Paused,
			Description: exBefore.Description, PauseReason: exBefore.PauseReason, PausedBy: exBefore.PausedBy,
		})
		_, _ = q.UpsertBackgroundJobKindPolicy(ctx, db.UpsertBackgroundJobKindPolicyParams{
			Kind: "DiscoverKnowledgeJob", Paused: diBefore.Paused,
			Description: diBefore.Description, PauseReason: diBefore.PauseReason, PausedBy: diBefore.PausedBy,
		})
	})

	// Start from unpaused so circuit can apply.
	_, _ = jobcontrol.SetPaused(ctx, q, "ExtractEntitiesJob", false)
	_, _ = jobcontrol.SetPaused(ctx, q, "DiscoverKnowledgeJob", false)

	jobcontrol.TripLLMKinds(ctx, q, "embeddings: status 402: payment required")

	ex, err := q.GetBackgroundJobKindPolicy(ctx, "ExtractEntitiesJob")
	require.NoError(t, err)
	require.True(t, ex.Paused)
	require.Equal(t, jobcontrol.PausedByCircuit, ex.PausedBy)

	di, err := q.GetBackgroundJobKindPolicy(ctx, "DiscoverKnowledgeJob")
	require.NoError(t, err)
	require.True(t, di.Paused)
	require.Equal(t, jobcontrol.PausedByCircuit, di.PausedBy)
}
