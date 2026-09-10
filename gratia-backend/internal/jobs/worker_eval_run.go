package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/evalrunner"

	"github.com/google/uuid"
)

// EvalRunJobArgs is the JSON payload for EvalRunJob.
type EvalRunJobArgs struct {
	RunID string `json:"run_id"`
}

// EvalRunWorker executes an evaluation suite run.
type EvalRunWorker struct {
	Queries *db.Queries
}

func (w *EvalRunWorker) Work(ctx context.Context, job *Job) error {
	var args EvalRunJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	runID, err := uuid.Parse(args.RunID)
	if err != nil || runID == uuid.Nil {
		return fmt.Errorf("%w: run_id required", ErrPermanent)
	}
	log.Printf("[EvalRun] job_id=%d run_id=%s attempt=%d/%d", job.ID, runID, job.Attempts, job.MaxAttempts)

	exec := &evalrunner.RunExecutor{Queries: w.Queries, JobID: job.ID}
	err = exec.ExecuteRun(ctx, runID)
	if err == nil {
		log.Printf("[EvalRun] completed run_id=%s", runID)
		return nil
	}
	if errors.Is(err, evalrunner.ErrPermanent) {
		return fmt.Errorf("%w: %v", ErrPermanent, err)
	}
	return err
}
