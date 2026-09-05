package eval

import (
	"context"
	"errors"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ApplySuiteSchedule sets enabled + preset and computes next_run_at.
func ApplySuiteSchedule(ctx context.Context, q *db.Queries, suiteID uuid.UUID, enabled bool, preset string) (db.GratiaEvalSuite, error) {
	preset, err := NormalizeSchedulePreset(preset)
	if err != nil {
		return db.GratiaEvalSuite{}, err
	}
	if enabled && preset == "" {
		return db.GratiaEvalSuite{}, errors.New("schedule_cron required when enabling")
	}
	var next pgtype.Timestamptz
	cron := pgtype.Text{}
	if enabled {
		cron = pgtype.Text{String: preset, Valid: true}
		next = knowledgesvc.ComputeNextSyncAt(preset)
	}
	return q.UpdateEvalSuiteSchedule(ctx, db.UpdateEvalSuiteScheduleParams{
		ID:              suiteID,
		ScheduleCron:    cron,
		ScheduleEnabled: enabled,
		NextRunAt:       next,
	})
}
