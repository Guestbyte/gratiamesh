package agentrun

import (
	"context"
	"fmt"

	"gratia/internal/agents"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func persistRunTrace(ctx context.Context, runID uuid.UUID, tools []agents.ToolExecutionHit, hits []agents.KnowledgeHit, runErr error, meta TraceMeta) error {
	payload, err := buildRunTraceJSON(tools, hits, runErr, meta)
	if err != nil {
		return fmt.Errorf("build agent run trace: %w", err)
	}
	if db.Pool == nil {
		return fmt.Errorf("persist agent run trace: database pool unavailable")
	}
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO gratia.agent_run_traces (run_id, trace, error_class)
		VALUES ($1, $2::jsonb, NULLIF($3, ''))
		ON CONFLICT (run_id) DO UPDATE SET
			trace = EXCLUDED.trace,
			error_class = EXCLUDED.error_class,
			updated_at = now()`, runID, payload, classifyRunError(runErr))
	if err != nil {
		return fmt.Errorf("persist agent run trace: %w", err)
	}
	return nil
}
