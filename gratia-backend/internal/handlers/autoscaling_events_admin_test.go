package handlers

import (
	"encoding/json"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

func TestAutoscalingEventFromRow(t *testing.T) {
	prev := int32(1)
	applied := int32(2)
	tid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	row := db.GratiaAutoscalingEvent{
		ID:               9,
		TargetType:       "worker",
		TargetID:         uuid.NullUUID{UUID: tid, Valid: true},
		TargetName:       "gratiamesh-dev-worker",
		Observed:         []byte(`{"queue_depth":4}`),
		PreviousReplicas: pgtype.Int4{Int32: prev, Valid: true},
		DesiredReplicas:  2,
		AppliedReplicas:  pgtype.Int4{Int32: applied, Valid: true},
		Reason:           "dry_run: scale_up",
		DryRun:           true,
		CreatedAt:        pgtype.Timestamptz{Time: time.Unix(1_700_000_000, 0).UTC(), Valid: true},
	}
	item := autoscalingEventFromRow(row)
	require.Equal(t, int64(9), item.ID)
	require.Equal(t, "worker", item.TargetType)
	require.NotNil(t, item.TargetID)
	require.Equal(t, tid.String(), *item.TargetID)
	require.Equal(t, &prev, item.PreviousReplicas)
	require.Equal(t, &applied, item.AppliedReplicas)
	require.True(t, item.DryRun)
	var obs map[string]any
	require.NoError(t, json.Unmarshal(item.Observed, &obs))
	require.EqualValues(t, 4, obs["queue_depth"])
}
