package jobcontrol_test

import (
	"context"
	"testing"

	"gratia/internal/db"
	"gratia/internal/jobcontrol"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSetMaxRunning_ParallelDefault(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	ctx := context.Background()
	kind := "MaxRunTuneJob_" + uuid.New().String()[:8]

	n := int32(2)
	row, err := jobcontrol.SetMaxRunning(ctx, q, kind, &n)
	require.NoError(t, err)
	require.True(t, row.MaxRunning.Valid)
	require.Equal(t, int32(2), row.MaxRunning.Int32)

	// 0 / nil → unlimited
	row, err = jobcontrol.SetMaxRunning(ctx, q, kind, nil)
	require.NoError(t, err)
	require.False(t, row.MaxRunning.Valid)

	// Clamp high
	hi := int32(999)
	row, err = jobcontrol.SetMaxRunning(ctx, q, kind, &hi)
	require.NoError(t, err)
	require.Equal(t, jobcontrol.MaxRunningCeil, row.MaxRunning.Int32)

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_job_kind_policy WHERE kind = $1`, kind)
	})
}
