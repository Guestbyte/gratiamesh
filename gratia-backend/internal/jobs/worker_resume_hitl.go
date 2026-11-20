package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gratia/internal/agentrun"
	"gratia/internal/db"

	"github.com/google/uuid"
)

// ResumeHITLWorker continues an agent run parked on tool approvals.
type ResumeHITLWorker struct {
	Queries *db.Queries
}

func (w *ResumeHITLWorker) Work(ctx context.Context, job *Job) error {
	var args struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: decode args: %v", ErrPermanent, err)
	}
	runID, err := uuid.Parse(args.RunID)
	if err != nil {
		return fmt.Errorf("%w: run_id: %v", ErrPermanent, err)
	}
	if err := agentrun.ResumeAfterHITL(ctx, w.Queries, runID); err != nil {
		if errors.Is(err, agentrun.ErrPermanentRun) || errors.Is(err, agentrun.ErrExternalAgent) {
			return fmt.Errorf("%w: %v", ErrPermanent, err)
		}
		return err
	}
	return nil
}
