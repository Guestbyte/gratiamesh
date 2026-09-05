package eval

import (
	"context"
	"fmt"

	"gratia/internal/db"
)

// HardGateWarning returns a non-nil warning when app_settings.eval_hard_gate_enabled
// is true and the agent's linked suite latest completed run fails soft-gate thresholds.
func HardGateWarning(ctx context.Context, q *db.Queries, agent db.GratiaAgent) (*EvalWarning, error) {
	if q == nil || !agent.EvalSuiteID.Valid {
		return nil, nil
	}
	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("app settings: %w", err)
	}
	if !settings.EvalHardGateEnabled {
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
