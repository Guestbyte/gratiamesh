package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"gratia/internal/agentrun"
	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
)

// AgentRunWorker executes async agent runs from gratia.agent_runs via AgentRunJob.
type AgentRunWorker struct {
	Queries *db.Queries
	Gateway llmgateway.Gateway
}

func (w *AgentRunWorker) Work(ctx context.Context, job *Job) error {
	var args struct {
		RunID uuid.UUID `json:"run_id"`
	}
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	if args.RunID == uuid.Nil {
		return fmt.Errorf("%w: run_id required", ErrPermanent)
	}

	log.Printf("[AgentRun] run_id=%s attempt=%d/%d", args.RunID, job.Attempts, job.MaxAttempts)

	err := agentrun.ExecuteStoredRun(ctx, w.Queries, args.RunID)
	if err == nil {
		log.Printf("[AgentRun] completed run_id=%s", args.RunID)
		return nil
	}
	if errors.Is(err, agentrun.ErrPermanentRun) || errors.Is(err, agentrun.ErrExternalAgent) {
		return fmt.Errorf("%w: %v", ErrPermanent, err)
	}
	return err
}
