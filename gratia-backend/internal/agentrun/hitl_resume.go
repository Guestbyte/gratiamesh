package agentrun

import (
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/jackc/pgx/v5/pgtype"
)

const hitlSystemMessage = "An action is waiting for operator approval."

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
		Content: hitlSystemMessage,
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

	retriever, _ := BuildRetriever(ctx, q, agent, nil)
	toolList, _, _ := BuildToolset(ctx, q, agent, retriever, nil, runID, "")
	toolsByName := map[string]agents.Tool{}
	for _, t := range toolList {
		toolsByName[t.Name] = t
	}

	// Tools decided during this resume run outside Run(), so record them for the trace.
	var decidedHits []agents.ToolExecutionHit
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
		if ok {
			switch d.status {
			case "approved":
				content = runApprovedTool(ctx, toolsByName, d.cp, tc)
				if note := strings.TrimSpace(d.reason); note != "" {
					content = injectApprovalNote(content, note)
				}
				metrics.IncHITL("approved")
			case "rejected":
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

func runApprovedTool(ctx context.Context, tools map[string]agents.Tool, cp hitlgate.Checkpoint, tc schema.ToolCall) string {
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
		return hitlgate.MarshalDecision("approved", "tool not available at resume")
	}
	result, err := t.Run(ctx, args)
	if err != nil {
		return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
	}
	return result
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
