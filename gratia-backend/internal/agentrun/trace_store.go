package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/runstep"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

// persistRunTraceSegment stores one segment of a run that pauses for HITL.
// Each segment (before a park, or one resume) only knows its own tools, so the
// segment stored earlier is prepended to keep the full trace in order.
func persistRunTraceSegment(ctx context.Context, runID uuid.UUID, tools []agents.ToolExecutionHit, hits []agents.KnowledgeHit, runErr error, meta TraceMeta) error {
	if db.Pool == nil {
		return fmt.Errorf("persist agent run trace: database pool unavailable")
	}
	var raw []byte
	err := db.Pool.QueryRow(ctx, `SELECT trace FROM gratia.agent_run_traces WHERE run_id=$1`, runID).Scan(&raw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("load agent run trace: %w", err)
	}
	var prev persistedRunTrace
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &prev)
	}
	tools, hits, meta = prependTraceSegment(prev, tools, hits, meta)
	return persistRunTrace(ctx, runID, tools, hits, runErr, meta)
}

// prependTraceSegment puts the previously stored segment before the new one.
func prependTraceSegment(prev persistedRunTrace, tools []agents.ToolExecutionHit, hits []agents.KnowledgeHit, meta TraceMeta) ([]agents.ToolExecutionHit, []agents.KnowledgeHit, TraceMeta) {
	prior := make([]agents.ToolExecutionHit, 0, len(prev.Tools)+len(tools))
	for _, t := range prev.Tools {
		prior = append(prior, agents.ToolExecutionHit{
			Name: t.Name, Args: t.Args, Result: t.Result, LatencyMS: t.LatencyMS,
			Backend: t.Backend, ToolType: t.ToolType, MCPServer: t.MCPServer, MCPCommand: t.MCPCommand, SQL: t.SQL,
		})
	}
	tools = append(prior, tools...)

	merged := append([]agents.KnowledgeHit(nil), prev.KnowledgeHits...)
	for _, h := range hits {
		dup := false
		for _, m := range merged {
			if m.ID == h.ID {
				dup = true
				break
			}
		}
		if !dup {
			merged = append(merged, h)
		}
	}

	cites := make([]agents.CitationHit, 0, len(prev.Citations)+len(meta.Citations))
	for _, c := range prev.Citations {
		cites = append(cites, agents.CitationHit{
			ChunkID: c.ChunkID, KnowledgeID: c.KnowledgeID, Score: c.Score, Snippet: c.Snippet,
			DocumentID: c.DocumentID, FileName: c.FileName, SourceURI: c.SourceURI, Via: c.Via,
		})
	}
	meta.Citations = append(cites, meta.Citations...)

	steps := make([]runstep.Step, 0, len(prev.ExecutionSteps)+len(meta.ExecutionSteps))
	for _, s := range prev.ExecutionSteps {
		steps = append(steps, runstep.Step{
			ID: s.ID, Kind: s.Kind, Status: s.Status, Tool: s.Tool,
			Agent: s.Agent, Label: s.Label, Detail: s.Detail, Style: s.Style,
		})
	}
	steps = append(steps, meta.ExecutionSteps...)
	for i := range steps {
		steps[i].Seq = i + 1
	}
	meta.ExecutionSteps = steps

	if len(meta.QuoteClaims) == 0 {
		meta.QuoteClaims = prev.QuoteClaims
	}
	if meta.GuardrailKind == "" {
		meta.GuardrailKind = prev.GuardrailKind
	}
	return tools, merged, meta
}

// runHasHITL reports whether the run was parked for approval at least once.
func runHasHITL(ctx context.Context, runID uuid.UUID) (bool, error) {
	if db.Pool == nil {
		return false, fmt.Errorf("database pool unavailable")
	}
	var ok bool
	err := db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gratia.hitl_requests WHERE run_id=$1)`, runID).Scan(&ok)
	return ok, err
}
