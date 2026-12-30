package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gratia/internal/agents"
	"gratia/internal/agents/memory"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/hitlgate"
	"gratia/internal/jobqueue"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"
	"gratia/internal/runstep"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func hitlSystemMessage(history []*schema.Message) string {
	lastUser := ""
	for i := len(history) - 1; i >= 0; i-- {
		if history[i] != nil && history[i].Role == schema.User && strings.TrimSpace(history[i].Content) != "" {
			lastUser = history[i].Content
			break
		}
	}
	if runstep.ResolveLocale(lastUser, "", "") == "es" {
		return "Hay una acción pendiente de tu aprobación."
	}
	return "An action is waiting for approval."
}

// parkRun persists ToolParkedError state and marks the run waiting_approval.
func parkRun(ctx context.Context, q *db.Queries, runID, sessionID uuid.UUID, parked *agents.ToolParkedError, agent db.GratiaAgent, result Result) error {
	if parked == nil {
		return fmt.Errorf("nil parked state")
	}
	hist, err := hitlgate.EncodeMessages(parked.BaseHistory)
	if err != nil {
		return fmt.Errorf("encode history: %w", err)
	}
	asst, err := json.Marshal(parked.Assistant)
	if err != nil {
		return fmt.Errorf("encode assistant: %w", err)
	}
	early, err := hitlgate.EncodeMessages(parked.EarlyResults)
	if err != nil {
		return fmt.Errorf("encode early results: %w", err)
	}
	raw, err := json.Marshal(hitlgate.ResumeState{
		SessionID:    sessionID.String(),
		History:      hist,
		Assistant:    asst,
		EarlyResults: early,
	})
	if err != nil {
		return fmt.Errorf("marshal hitl_resume: %w", err)
	}
	// Keep tools/steps executed before the pause; the resumed segment is merged later.
	if err := persistRunTraceSegment(ctx, runID, result.ToolExecutions, result.KnowledgeHits, nil, traceMetaFromResult(agent, result)); err != nil {
		return err
	}
	if err := q.MarkAgentRunWaitingApproval(ctx, db.MarkAgentRunWaitingApprovalParams{
		ID:         runID,
		HitlResume: raw,
	}); err != nil {
		return fmt.Errorf("mark waiting_approval: %w", err)
	}
	store := memory.NewPostgresMessageStore(q)
	_ = store.Append(ctx, sessionID, &schema.Message{
		Role:    schema.System,
		Content: hitlSystemMessage(parked.BaseHistory),
	})
	return nil
}

// MaybeEnqueueHITLResume enqueues ResumeHITLJob when the run has no pending HITL left.
func MaybeEnqueueHITLResume(ctx context.Context, q *db.Queries, runID uuid.UUID) error {
	if runID == uuid.Nil {
		return nil
	}
	_, _ = q.ExpireHITLRequestsByRun(ctx, uuid.NullUUID{UUID: runID, Valid: true})
	n, err := q.CountPendingHITLByRun(ctx, uuid.NullUUID{UUID: runID, Valid: true})
	if err != nil {
		return fmt.Errorf("count pending hitl: %w", err)
	}
	if n > 0 {
		return nil
	}
	return jobqueue.Enqueue(ctx, q, KindResumeHITL, map[string]string{
		"run_id": runID.String(),
	}, 3)
}

// KindResumeHITL is the background job kind for continuing a parked run.
const KindResumeHITL = "ResumeHITLJob"

// ResumeAfterHITL continues a parked run: apply decisions, then finish the graph.
func ResumeAfterHITL(ctx context.Context, q *db.Queries, runID uuid.UUID) error {
	run, err := q.GetAgentRunByID(ctx, runID)
	if err != nil {
		return fmt.Errorf("get run: %w", err)
	}
	if run.UserID != uuid.Nil {
		ctx = auth.ContextWithUserID(ctx, run.UserID)
	}
	if run.Status != "waiting_approval" {
		return nil
	}
	if len(run.HitlResume) == 0 {
		return fmt.Errorf("%w: missing hitl_resume", ErrPermanentRun)
	}
	var state hitlgate.ResumeState
	if err := json.Unmarshal(run.HitlResume, &state); err != nil {
		return fmt.Errorf("%w: unmarshal hitl_resume: %w", ErrPermanentRun, err)
	}
	sessionID, err := uuid.Parse(state.SessionID)
	if err != nil {
		return fmt.Errorf("%w: session_id: %w", ErrPermanentRun, err)
	}

	agent, err := q.GetAgentByID(ctx, run.AgentID)
	if err != nil {
		return fmt.Errorf("get agent: %w", err)
	}

	base, err := hitlgate.DecodeMessages(state.History)
	if err != nil {
		return fmt.Errorf("decode history: %w", err)
	}
	var assistant schema.Message
	if err := json.Unmarshal(state.Assistant, &assistant); err != nil {
		return fmt.Errorf("decode assistant: %w", err)
	}
	early, err := hitlgate.DecodeMessages(state.EarlyResults)
	if err != nil {
		return fmt.Errorf("decode early: %w", err)
	}

	rows, err := q.ListHITLRequestsByRun(ctx, uuid.NullUUID{UUID: runID, Valid: true})
	if err != nil {
		return fmt.Errorf("list hitl: %w", err)
	}

	type decided struct {
		status string
		reason string
		cp     hitlgate.Checkpoint
	}
	byCall := map[string]decided{}
	for _, row := range rows {
		if row.Status == "pending" {
			continue
		}
		var cp hitlgate.Checkpoint
		_ = json.Unmarshal(row.Checkpoint, &cp)
		if cp.ToolCallID == "" {
			cp.ToolCallID = row.ID.String()
			cp.ToolName = row.ToolName
			cp.Args = json.RawMessage(row.ArgsPreview)
		}
		byCall[cp.ToolCallID] = decided{status: row.Status, reason: row.DecisionReason, cp: cp}
	}

	history := append([]*schema.Message(nil), base...)
	history = append(history, &assistant)
	history = append(history, early...)

	toolCtx := withToolScope(ctx, agent, Options{SessionID: sessionID, RunID: runID})
	retriever, _ := BuildRetriever(toolCtx, q, agent, nil)
	toolList, _, _ := BuildToolset(toolCtx, q, agent, retriever, nil, runID, "")
	toolsByName := map[string]agents.Tool{}
	for _, t := range toolList {
		toolsByName[t.Name] = t
	}

	// Tools decided during this resume run outside Run(), so record them for the trace.
	var decidedHits []agents.ToolExecutionHit
	var decisions []hitlStepDecision
	var failedSteps []persistedStep
	for _, tc := range assistant.ToolCalls {
		found := false
		for _, er := range early {
			if er != nil && er.ToolCallID == tc.ID {
				found = true
				break
			}
		}
		if found {
			continue
		}
		d, ok := byCall[tc.ID]
		content := hitlgate.MarshalDecision("expired", "approval expired")
		toolStarted := time.Now()
		decision := "expired"
		if ok {
			switch d.status {
			case "approved":
				decision = "approved"
				var toolErr error
				content, toolErr = runApprovedTool(toolCtx, toolsByName, d.cp, tc)
				if toolErr != nil && agent.ShowExecutionSteps {
					name := d.cp.ToolName
					if name == "" {
						name = tc.Function.Name
					}
					failedSteps = append(failedSteps, persistedStep{
						ID: "tool:" + tc.ID, Kind: "tool_error", Status: "error", Tool: name,
						Label:  runstep.Label("en", runstep.Step{Kind: "tool_error", Tool: name}),
						Detail: truncateTraceText(redactTraceText(toolErr.Error()), 140),
					})
				}
				if note := strings.TrimSpace(d.reason); note != "" {
					content = injectApprovalNote(content, note)
				}
				metrics.IncHITL("approved")
			case "rejected":
				decision = "rejected"
				content = hitlgate.MarshalDecision("rejected", d.reason)
				metrics.IncHITL("rejected")
			default:
				content = hitlgate.MarshalDecision("expired", d.reason)
				metrics.IncHITL("expired")
			}
		} else {
			metrics.IncHITL("expired")
		}
		name, args := tc.Function.Name, tc.Function.Arguments
		if ok {
			if d.cp.ToolName != "" {
				name = d.cp.ToolName
			}
			if len(d.cp.Args) > 0 {
				args = string(d.cp.Args)
			}
		}
		decisions = append(decisions, hitlStepDecision{callID: tc.ID, tool: name, decision: decision})
		decidedHits = append(decidedHits, agents.ToolExecutionHit{
			Name: name, Args: args, Result: truncateTraceText(content, 500),
			LatencyMS: time.Since(toolStarted).Milliseconds(),
		})
		history = append(history, &schema.Message{
			Role:       schema.Tool,
			Content:    content,
			ToolCallID: tc.ID,
			Name:       tc.Function.Name,
		})
	}

	// Persist decisions now so they survive another pause or a later failure.
	if err := closeHITLSteps(ctx, runID, decisions, failedSteps); err != nil {
		// The approved tools may already have run; do not retry the resume because of trace metadata.
		slog.WarnContext(ctx, "close hitl steps", "run_id", runID, "error", err)
	}

	if err := q.MarkAgentRunRunning(ctx, runID); err != nil {
		return fmt.Errorf("mark running: %w", err)
	}
	_ = q.ClearAgentRunHITLResume(ctx, runID)

	store := memory.NewSliceMessageStore(history)
	// High limit so resume history is not truncated.
	agent.ChatMemoryLimit = int32(len(history) + 8)
	started := time.Now()
	ctx, usageAcc := llmgateway.WithUsageAccumulator(ctx)
	result, err := Run(ctx, q, agent, Options{
		SessionID:  sessionID,
		RunID:      runID,
		Store:      store,
		EmitStep:   func(runstep.Step) {},
		StepLocale: "en",
	})
	recordStoredRunUsage(ctx, q, run, agent, usageAcc, started, err)
	result.ToolExecutions = append(decidedHits, result.ToolExecutions...)

	if err != nil {
		if parked, ok := agents.AsToolParked(err); ok {
			return parkRun(ctx, q, runID, sessionID, parked, agent, result)
		}
		return markRunFailed(ctx, q, runID, AsyncRunInput{SessionID: sessionID}, err, result)
	}
	if err := persistRunTraceSegment(ctx, runID, result.ToolExecutions, result.KnowledgeHits, nil, traceMetaFromResult(agent, result)); err != nil {
		return err
	}

	pgStore := memory.NewPostgresMessageStore(q)
	if result.Message != nil {
		_ = pgStore.Append(ctx, sessionID, result.Message)
	}
	out := AsyncRunOutput{AgentIndicator: agent.Indicator}
	if result.Message != nil {
		out.Response = result.Message.Content
	}
	outJSON, _ := json.Marshal(out)
	_, err = q.UpdateAgentRunStatus(ctx, db.UpdateAgentRunStatusParams{
		ID:          runID,
		Status:      "completed",
		Output:      outJSON,
		TokensIn:    pgtype.Int4{Int32: usageAcc.PromptTokens, Valid: true},
		TokensOut:   pgtype.Int4{Int32: usageAcc.CompletionTokens, Valid: true},
		CompletedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("complete run: %w", err)
	}
	return nil
}

func runApprovedTool(ctx context.Context, tools map[string]agents.Tool, cp hitlgate.Checkpoint, tc schema.ToolCall) (string, error) {
	name := cp.ToolName
	if name == "" {
		name = tc.Function.Name
	}
	args := cp.Args
	if len(args) == 0 {
		args = json.RawMessage(tc.Function.Arguments)
	}
	t, ok := tools[name]
	if !ok || t.Run == nil {
		return hitlgate.MarshalDecision("approved", "tool not available at resume"), fmt.Errorf("%s: tool not available at resume", name)
	}
	result, err := t.Run(ctx, args)
	if err != nil {
		return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error()), err
	}
	return result, nil
}

func injectApprovalNote(toolResult, note string) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(toolResult), &obj); err != nil {
		return toolResult
	}
	obj["approval_note"] = note
	b, err := json.Marshal(obj)
	if err != nil {
		return toolResult
	}
	return string(b)
}

type hitlStepDecision struct {
	callID   string
	tool     string
	decision string
}

func closeHITLSteps(ctx context.Context, runID uuid.UUID, decisions []hitlStepDecision, failed []persistedStep) error {
	if db.Pool == nil {
		return fmt.Errorf("database pool unavailable")
	}
	var raw []byte
	err := db.Pool.QueryRow(ctx, "SELECT trace FROM gratia.agent_run_traces WHERE run_id=$1", runID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var trace map[string]json.RawMessage
	if err := json.Unmarshal(raw, &trace); err != nil {
		return err
	}
	var steps []persistedStep
	if v, ok := trace["execution_steps"]; ok {
		if err := json.Unmarshal(v, &steps); err != nil {
			return err
		}
	}
	for i := range steps {
		s := &steps[i]
		if s.Kind != "hitl_pending" || s.Status != "running" {
			continue
		}
		for _, d := range decisions {
			callID := strings.TrimSpace(d.callID)
			if callID == "" {
				callID = d.tool
			}
			if s.ID == "tool:"+callID || s.ID == "hitl:"+d.tool {
				locale := "en"
				if strings.HasPrefix(s.Label, "Esperando confirmación") {
					locale = "es"
				}
				s.Kind = "hitl_" + d.decision
				s.Status = "done"
				s.Detail = d.decision
				s.Label = runstep.Label(locale, runstep.Step{Kind: s.Kind, Tool: s.Tool})
				break
			}
		}
	}
	for _, f := range failed {
		if len(steps) < maxTraceSteps {
			f.Seq = len(steps) + 1
			steps = append(steps, f)
		}
	}
	encoded, err := json.Marshal(steps)
	if err != nil {
		return err
	}
	trace["execution_steps"] = encoded
	raw, err = json.Marshal(trace)
	if err != nil {
		return err
	}
	_, err = db.Pool.Exec(ctx, "UPDATE gratia.agent_run_traces SET trace=$2::jsonb, updated_at=now() WHERE run_id=$1", runID, raw)
	return err
}
