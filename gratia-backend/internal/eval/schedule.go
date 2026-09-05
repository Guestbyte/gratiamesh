package eval

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gratia/internal/db"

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
		next = ComputeNextEvalAt(preset)
	}
	return q.UpdateEvalSuiteSchedule(ctx, db.UpdateEvalSuiteScheduleParams{
		ID:              suiteID,
		ScheduleCron:    cron,
		ScheduleEnabled: enabled,
		NextRunAt:       next,
	})
}

// ComputeNextEvalAt returns the next run time for an eval schedule preset (Nd days).
func ComputeNextEvalAt(preset string) pgtype.Timestamptz {
	normalized, err := NormalizeSchedulePreset(preset)
	if err != nil || normalized == "" {
		return pgtype.Timestamptz{Valid: false}
	}
	if !strings.HasSuffix(normalized, "d") {
		return pgtype.Timestamptz{Valid: false}
	}
	n, err := strconv.Atoi(strings.TrimSuffix(normalized, "d"))
	if err != nil || n <= 0 {
		return pgtype.Timestamptz{Valid: false}
	}
	t := time.Now().UTC().Add(time.Duration(n) * 24 * time.Hour)
	return pgtype.Timestamptz{Time: t, Valid: true}
}

// ParseScheduleDays extracts N from an Nd preset after normalization.
func ParseScheduleDays(preset string) (int, error) {
	normalized, err := NormalizeSchedulePreset(preset)
	if err != nil {
		return 0, err
	}
	if normalized == "" {
		return 0, fmt.Errorf("empty preset")
	}
	if !strings.HasSuffix(normalized, "d") {
		return 0, fmt.Errorf("invalid preset %q", preset)
	}
	n, err := strconv.Atoi(strings.TrimSuffix(normalized, "d"))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid preset %q", preset)
	}
	return n, nil
}
