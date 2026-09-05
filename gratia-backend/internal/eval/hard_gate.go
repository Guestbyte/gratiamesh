package eval

import (
	"context"
	"errors"
	"fmt"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrHardGate is returned when eval hard gate blocks a mutate operation.
var ErrHardGate = errors.New("eval hard gate")

// HardGateWarning returns a non-nil warning when app_settings.eval_hard_gate_enabled
// is true and the agent's linked suite latest completed run fails soft-gate thresholds.
func HardGateWarning(ctx context.Context, q *db.Queries, agent db.GratiaAgent) (*EvalWarning, error) {
	if q == nil || !agent.EvalSuiteID.Valid {
		return nil, nil
	}
	enabled, err := hardGateEnabled(ctx, q)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, nil
	}
	suite, err := q.GetEvalSuiteByID(ctx, agent.EvalSuiteID.UUID)
	if err != nil {
		return nil, nil
	}
	run, err := q.GetLatestCompletedEvalRunForSuite(ctx, suite.ID)
	if err != nil {
		return nil, nil
	}
	return SoftGateFromRun(suite.Name, suite.Thresholds, run.Summary, run.Comparison, suite.ID.String(), run.ID.String()), nil
}

// HardGateAgainstRun checks hard gate using an explicit eval run (e.g. improve best_run).
// Returns nil when hard gate is off, run missing, or soft gate passes.
func HardGateAgainstRun(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite, runID uuid.UUID) (*EvalWarning, error) {
	if q == nil || runID == uuid.Nil {
		return nil, nil
	}
	enabled, err := hardGateEnabled(ctx, q)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, nil
	}
	run, err := q.GetEvalRunByID(ctx, runID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get run: %w", err)
	}
	if run.Status != "completed" {
		return nil, nil
	}
	return SoftGateFromRun(suite.Name, suite.Thresholds, run.Summary, run.Comparison, suite.ID.String(), run.ID.String()), nil
}

func hardGateEnabled(ctx context.Context, q *db.Queries) (bool, error) {
	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		return false, fmt.Errorf("app settings: %w", err)
	}
	return settings.EvalHardGateEnabled, nil
}

// FormatHardGateError builds a client-facing error string.
func FormatHardGateError(w *EvalWarning) string {
	if w == nil {
		return ErrHardGate.Error()
	}
	return fmt.Sprintf("%s: %s", ErrHardGate.Error(), w.Message)
}
