package jobs_test

import (
	"context"
	"testing"

	"gratia/internal/db"
	"gratia/internal/jobs"

	"github.com/stretchr/testify/require"
)

func TestEnqueueReconcileSkipsWhenBifrostMirrorNotRequired(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()

	need, err := jobs.BifrostMirrorRequired(ctx, q)
	require.NoError(t, err)
	if need {
		t.Skip("postgres has an enabled provider with upstream=bifrost")
	}

	before, err := q.CountPendingBackgroundJobsByKind(ctx, jobs.KindReconcileBifrost)
	require.NoError(t, err)

	require.NoError(t, jobs.EnqueueReconcileBifrost(ctx, q, 2))

	after, err := q.CountPendingBackgroundJobsByKind(ctx, jobs.KindReconcileBifrost)
	require.NoError(t, err)
	require.Equal(t, before, after)
}
