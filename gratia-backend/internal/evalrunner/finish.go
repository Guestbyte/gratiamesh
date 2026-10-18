package evalrunner

import (
	"context"
	"fmt"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/metrics"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func finishFailed(ctx context.Context, q *db.Queries, runID uuid.UUID, cause error) error {
	_, _ = q.UpdateEvalRunFinished(ctx, db.UpdateEvalRunFinishedParams{
		ID:           runID,
		Status:       "failed",
		TotalTokens:  0,
		TotalCostUsd: numericFromFloat(0),
		ErrorMessage: pgtype.Text{String: cause.Error(), Valid: true},
	})
	metrics.RecordEvalRunFinished("failed", 0, 0)
	suiteID := uuid.Nil
	if run, err := q.GetEvalRunByID(ctx, runID); err == nil {
		suiteID = run.SuiteID
	}
	alerts.MaybeEvalRunFailed(ctx, q, runID, suiteID, cause.Error())
	return fmt.Errorf("%w: %v", ErrPermanent, cause)
}

