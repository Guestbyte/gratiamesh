package jobcontrol_test

import (
	"context"
	"errors"
	"testing"

	"gratia/internal/db"
	"gratia/internal/jobcontrol"
	"gratia/internal/jobqueue"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestEnqueue_BlockedWhenKindCircuitPaused(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()
	kind := "CircuitEnqueueBlockJob_" + uuid.New().String()[:8]

	require.NoError(t, jobcontrol.TripCircuit(ctx, q, kind, "status 402"))
	t.Cleanup(func() {
		_, _ = jobcontrol.SetPaused(ctx, q, kind, false)
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_job_kind_policy WHERE kind = $1`, kind)
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_jobs WHERE kind = $1`, kind)
	})

	err := jobqueue.Enqueue(ctx, q, kind, map[string]string{"x": "1"}, 3)
	require.True(t, errors.Is(err, jobcontrol.ErrKindPaused), "got %v", err)
}
