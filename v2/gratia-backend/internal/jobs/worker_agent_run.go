package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
)

// AgentRunWorker is the async counterpart of POST /api/v1/agents/{id}/run.
// Currently a stub that only confirms the run row exists; the synchronous
// path in handlers/agent_run.go remains the production path. Kept here as
// a placeholder so background scheduling can be wired without changing the
// runner's switch statement.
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

	log.Printf("[AgentRun] run_id=%s attempt=%d/%d", args.RunID, job.Attempts, job.MaxAttempts)

	_, err := w.Queries.GetAgentRunByID(ctx, args.RunID)
	if err != nil {
		return fmt.Errorf("get agent run: %w", err)
	}

	log.Printf("[AgentRun] completed run_id=%s", args.RunID)
	return nil
}
