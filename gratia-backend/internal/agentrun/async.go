package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gratia/internal/agents"
	"gratia/internal/audit"
	"gratia/internal/agents/memory"
	"gratia/internal/alerts"
	"gratia/internal/auth"
	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/jobqueue"
	"gratia/internal/llmgateway"
	"gratia/internal/runstep"
	"gratia/internal/runtimeconfig"
	"gratia/internal/sandbox/workspace"
	"gratia/internal/tools"
	"gratia/internal/webhooks"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const asyncRunMaxAttempts int32 = 3

// AsyncRunInput is persisted on gratia.agent_runs.input.
type AsyncRunInput struct {
	SessionID     uuid.UUID `json:"session_id"`
	Message       string    `json:"message"`
	AttachmentIDs []string  `json:"attachment_ids,omitempty"`
	// Autonomous / webhook metadata (PLAN_AGENT_IDENTITY / WEBHOOKS_PLAN D6).
	ActingMode        string `json:"acting_mode,omitempty"` // e.g. "autonomous"
	TriggerKind       string `json:"trigger,omitempty"`            // e.g. "webhook", "routine"
	RoutineID         string `json:"routine_id,omitempty"`
	AllowSandboxExec  bool   `json:"allow_sandbox_exec,omitempty"`
	WebhookDeliveryID string `json:"webhook_delivery_id,omitempty"`
}

// AsyncRunOutput is stored on gratia.agent_runs.output when completed.
type AsyncRunOutput struct {
	AgentIndicator  string            `json:"agent_indicator"`
	Response        string            `json:"response"`
	CalledAgent     string            `json:"called_agent,omitempty"`
	CalledAgentName string            `json:"called_agent_name,omitempty"`
	ToolCalls       []schema.ToolCall `json:"tool_calls,omitempty"`
}

// ScheduleAsyncRun creates a pending agent_runs row and enqueues AgentRunJob.
func ScheduleAsyncRun(
	ctx context.Context,
	q *db.Queries,
	agentID, userID, sessionID uuid.UUID,
	message string,
	attachmentIDs []string,
) (uuid.UUID, error) {
	return ScheduleAsyncRunInput(ctx, q, agentID, userID, AsyncRunInput{
		SessionID:     sessionID,
		Message:       message,
		AttachmentIDs: attachmentIDs,
	})
}

// ScheduleAsyncRunInput enqueues a run from a full AsyncRunInput payload.
func ScheduleAsyncRunInput(
	ctx context.Context,
	q *db.Queries,
	agentID, userID uuid.UUID,
	in AsyncRunInput,
) (uuid.UUID, error) {
	if err := runtimeconfig.Check(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("runtime execution gate: %w", err)
	}
	inJSON, err := json.Marshal(in)
	if err != nil {
		return uuid.Nil, fmt.Errorf("marshal run input: %w", err)
	}

	run, err := q.CreateAgentRun(ctx, db.CreateAgentRunParams{
		AgentID: agentID,
		UserID:  userID,
		Status:  "pending",
		Input:   inJSON,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("create agent run: %w", err)
	}

	if err := jobqueue.EnqueueAtPriority(ctx, q, jobqueue.KindAgentRun, map[string]uuid.UUID{
		"run_id": run.ID,
	}, asyncRunMaxAttempts, time.Time{}, 5); err != nil {
		return uuid.Nil, fmt.Errorf("enqueue agent run job: %w", err)
	}
	webhooks.EmitAgentRunStarted(ctx, run.ID, agentID, in.TriggerKind)
	return run.ID, nil
}

// ExecuteStoredRun loads a pending/running run and executes the agent graph.
func ExecuteStoredRun(ctx context.Context, q *db.Queries, runID uuid.UUID) error {
	run, err := q.GetAgentRunByID(ctx, runID)
	if err != nil {
		return fmt.Errorf("get agent run: %w", err)
	}
	if run.UserID != uuid.Nil {
		ctx = auth.ContextWithUserID(ctx, run.UserID)
	}
	if run.Status == "pending" || run.Status == "running" {
		if gateErr := runtimeconfig.Check(ctx); gateErr != nil {
			var gateInput AsyncRunInput
			_ = json.Unmarshal(run.Input, &gateInput)
			return markRunFailed(ctx, q, runID, gateInput, fmt.Errorf("%w: runtime execution gate: %w", ErrPermanentRun, gateErr))
		}
	}
	switch run.Status {
	case "completed", "failed", "cancelled", "waiting_approval":
		// waiting_approval is resumed by ResumeHITLJob, not AgentRunJob reclaim.
		return nil
	case "pending":
		if err := q.MarkAgentRunRunning(ctx, runID); err != nil {
			return fmt.Errorf("mark running: %w", err)
		}
	case "running":
		// allow reclaim retry
	default:
		return fmt.Errorf("%w: unexpected run status %q", ErrPermanentRun, run.Status)
	}

	var in AsyncRunInput
	if err := json.Unmarshal(run.Input, &in); err != nil {
		return markRunFailed(ctx, q, runID, AsyncRunInput{}, fmt.Errorf("%w: unmarshal input: %w", ErrPermanentRun, err))
	}

	agent, err := q.GetAgentByID(ctx, run.AgentID)
	if err != nil {
		return fmt.Errorf("get agent: %w", err)
	}
	if !agent.Enabled {
		return markRunFailed(ctx, q, runID, in, fmt.Errorf("%w: agent disabled", ErrPermanentRun))
	}
	if agents.NormalizeAgentType(agent.AgentType) == agents.TypeExternal {
		return markRunFailed(ctx, q, runID, in, ErrExternalAgent)
	}

	store := memory.NewPostgresMessageStore(q)
	started := time.Now()
	if strings.TrimSpace(in.Message) != "" {
		_ = store.Append(ctx, in.SessionID, &schema.Message{
			Role:    schema.User,
			Content: in.Message,
		})
	}
	if ids := chatmedia.ParseAttachmentIDs(in.AttachmentIDs); len(ids) > 0 {
		if mid := chatmedia.LastMessageIDForSession(ctx, q, in.SessionID, "user"); mid != uuid.Nil {
			chatmedia.LinkAttachmentsToMessage(ctx, q, in.SessionID, mid, ids)
		}
		tools.ArchiveSessionChatAttachments(ctx, q, in.SessionID, ids)
	}

	if in.TriggerKind == "routine" {
		ctx = workspace.WithRoutineExecution(ctx, in.AllowSandboxExec)
		defer func() {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			_ = workspace.DefaultManager(q).CloseChatSession(cleanupCtx, in.SessionID, run.UserID, true, "routine_completed")
		}()
	}
	ctx, usageAcc := llmgateway.WithUsageAccumulator(ctx)
	result, err := Run(ctx, q, agent, Options{
		SessionID:  in.SessionID,
		RunID:      runID,
		Store:      store,
		EmitStep:   func(runstep.Step) {},
		StepLocale: runstep.ResolveLocale(in.Message, "", ""),
	})
	recordStoredRunUsage(ctx, q, run, agent, usageAcc, started, err)

	if err != nil {
		if parked, ok := agents.AsToolParked(err); ok {
			return parkRun(ctx, q, runID, in.SessionID, parked, agent, result)
		}
		if errors.Is(err, ErrExternalAgent) || errors.Is(err, ErrPermanentRun) {
			return markRunFailed(ctx, q, runID, in, err, result)
		}
		if traceErr := persistRunTrace(ctx, runID, result.ToolExecutions, result.KnowledgeHits, err, traceMetaFromResult(agent, result)); traceErr != nil {
			return traceErr
		}
		return fmt.Errorf("agent run: %w", err)
	}
	if err := persistRunTrace(ctx, runID, result.ToolExecutions, result.KnowledgeHits, nil, traceMetaFromResult(agent, result)); err != nil {
		return err
	}
	if result.GuardrailKind != "" {
		alerts.MaybeAgentGuardrailHit(ctx, q, runID, agent.ID, result.GuardrailKind)
	}

	if result.Message != nil {
		_ = store.Append(ctx, in.SessionID, result.Message)
		knowledges := chatmedia.ResolveKnowledgeHits(ctx, q, knowledgeHitsInput(result.KnowledgeHits))
		if len(knowledges) == 0 && len(result.KnowledgeIDs) > 0 {
			knowledges = chatmedia.ResolveKnowledgeRefs(ctx, q, result.KnowledgeIDs)
		}
		var subagents []map[string]string
		if result.CalledAgent != "" || result.CalledAgentName != "" {
			name := result.CalledAgentName
			if name == "" {
				name = result.CalledAgent
			}
			subagents = []map[string]string{{"id": result.CalledAgent, "name": name}}
		}
		runMeta := chatmedia.AssistantRunMeta{AgentUsed: agent.Name}
		if agent.LLMID.Valid {
			if llm, llmErr := q.GetLLMByID(ctx, agent.LLMID.UUID); llmErr == nil {
				runMeta.ModelUsed = llmgateway.ModelLabel(llm.Provider, llm.ModelName, llm.Name)
				if effort := llmgateway.EffectiveReasoningEffort(agent.ReasoningEffort, llm.ReasoningEffort); effort != nil {
					runMeta.ReasoningEffort = *effort
				}
			}
		}
		runMeta.ExecutionSteps = runstep.Meta(result.ExecutionSteps)
		runMeta.Citations = citationsForAsyncPersist(ctx, q, result.Citations)
		runMeta.QuoteClaims = quoteClaimsMaps(result.QuoteClaims)
		chatmedia.SetLastAssistantTelemetry(ctx, q, in.SessionID, usageAcc.PromptTokens, usageAcc.CompletionTokens, int32(time.Since(started).Milliseconds()), knowledges, subagents, toolExecutionsInput(result.ToolExecutions), runMeta)
	}

	out := AsyncRunOutput{
		AgentIndicator:  result.AgentIndicator,
		CalledAgent:     result.CalledAgent,
		CalledAgentName: result.CalledAgentName,
		ToolCalls:       result.ToolCalls,
	}
	if result.Message != nil {
		out.Response = result.Message.Content
	}
	outJSON, err := json.Marshal(out)
	if err != nil {
		return markRunFailed(ctx, q, runID, in, fmt.Errorf("%w: marshal output: %w", ErrPermanentRun, err))
	}

	_, err = q.UpdateAgentRunStatus(ctx, db.UpdateAgentRunStatusParams{
		ID:          runID,
		Status:      "completed",
		Output:      outJSON,
		TokensIn:    pgtype.Int4{Int32: usageAcc.PromptTokens, Valid: true},
		TokensOut:   pgtype.Int4{Int32: usageAcc.CompletionTokens, Valid: true},
		CompletedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("update run completed: %w", err)
	}
	{
		var llmID uuid.UUID
		if agent.LLMID.Valid {
			llmID = agent.LLMID.UUID
		}
		audit.RecordChatAnswer(ctx, q, audit.ChatAnswer{
			AgentID:    agent.ID,
			SessionID:  in.SessionID,
			LLMID:      llmID,
			Model:      agent.Indicator,
			AnswerText: out.Response,
			Citations:  result.Citations,
			Channel:    "app_async",
		})
	}
	syncWebhookDelivery(ctx, q, in, "succeeded", "")
	if updated, gerr := q.GetAgentRunByID(ctx, runID); gerr == nil {
		webhooks.EmitAgentRunCompleted(ctx, q, updated, in.TriggerKind)
	}
	return nil
}

func knowledgeHitsInput(hits []agents.KnowledgeHit) []chatmedia.KnowledgeHitInput {
	if len(hits) == 0 {
		return nil
	}
	out := make([]chatmedia.KnowledgeHitInput, len(hits))
	for i, h := range hits {
		out[i] = chatmedia.KnowledgeHitInput{
			ID:        h.ID,
			Chunks:    h.Chunks,
			BestScore: h.BestScore,
			Via:       h.Via,
		}
	}
	return out
}

func quoteClaimsMaps(claims []guardrails.QuoteClaim) []map[string]any {
	if len(claims) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(claims))
	for _, c := range claims {
		m := map[string]any{"quote": c.Quote, "verified": c.Verified}
		if c.ChunkID != "" {
			m["chunk_id"] = c.ChunkID
		}
		if c.KnowledgeID != "" {
			m["knowledge_id"] = c.KnowledgeID
		}
		if c.DocumentID != "" {
			m["document_id"] = c.DocumentID
		}
		if c.CharStart != nil {
			m["char_start"] = *c.CharStart
		}
		if c.CharEnd != nil {
			m["char_end"] = *c.CharEnd
		}
		out = append(out, m)
	}
	return out
}

func citationsForAsyncPersist(ctx context.Context, q *db.Queries, hits []agents.CitationHit) []map[string]string {
	if len(hits) == 0 {
		return nil
	}
	in := make([]chatmedia.CitationInput, len(hits))
	for i, c := range hits {
		in[i] = chatmedia.CitationInput{
			ChunkID:     c.ChunkID,
			KnowledgeID: c.KnowledgeID,
			Score:       c.Score,
			Snippet:     c.Snippet,
			DocumentID:  c.DocumentID,
			FileName:    c.FileName,
			SourceURI:   c.SourceURI,
			Via:         c.Via,
		}
	}
	return chatmedia.ResolveCitations(ctx, q, in)
}

func toolExecutionsInput(hits []agents.ToolExecutionHit) []map[string]string {
	if len(hits) == 0 {
		return nil
	}
	inputs := make([]chatmedia.ToolExecutionInput, len(hits))
	for i, h := range hits {
		inputs[i] = chatmedia.ToolExecutionInput{
			Name:       h.Name,
			Args:       h.Args,
			Result:     h.Result,
			Backend:    h.Backend,
			ToolType:   h.ToolType,
			MCPServer:  h.MCPServer,
			MCPCommand: h.MCPCommand,
			LatencyMS:  h.LatencyMS,
		}
	}
	return chatmedia.ResolveToolExecutions(inputs)
}

func markRunFailed(ctx context.Context, q *db.Queries, runID uuid.UUID, in AsyncRunInput, err error, results ...Result) error {
	var tools []agents.ToolExecutionHit
	var hits []agents.KnowledgeHit
	var meta TraceMeta
	if len(results) > 0 {
		tools = results[0].ToolExecutions
		hits = results[0].KnowledgeHits
		meta = TraceMeta{
			Citations:     results[0].Citations,
			GuardrailKind: results[0].GuardrailKind,
			SchemaOK:      results[0].SchemaOK,
			SchemaError:   results[0].SchemaError,
		}
	}
	if run, gerr := q.GetAgentRunByID(ctx, runID); gerr == nil {
		if agent, aerr := q.GetAgentByID(ctx, run.AgentID); aerr == nil {
			meta.AgentVersion = agent.LiveVersionNumber
			meta.PromptHash = promptHashForAgent(agent)
		}
	}
	persist := persistRunTrace
	if hitl, herr := runHasHITL(ctx, runID); herr == nil && hitl {
		// A run resumed after HITL only carries this segment; keep earlier ones.
		persist = persistRunTraceSegment
	}
	if traceErr := persist(ctx, runID, tools, hits, err, meta); traceErr != nil {
		return traceErr
	}
	msg := err.Error()
	_, _ = q.UpdateAgentRunStatus(ctx, db.UpdateAgentRunStatusParams{
		ID:          runID,
		Status:      "failed",
		Error:       pgtype.Text{String: msg, Valid: true},
		CompletedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	})
	syncWebhookDelivery(ctx, q, in, "failed", msg)
	if run, gerr := q.GetAgentRunByID(ctx, runID); gerr == nil {
		webhooks.EmitAgentRunFailed(ctx, q, runID, run.AgentID, msg, in.TriggerKind)
		alerts.MaybeAgentRunFailed(ctx, q, runID, run.AgentID, msg, in.TriggerKind)
	}
	if errors.Is(err, ErrPermanentRun) || errors.Is(err, ErrExternalAgent) {
		return fmt.Errorf("%w: %s", ErrPermanentRun, msg)
	}
	return err
}

// syncWebhookDelivery updates inbound delivery status when the run was
// scheduled from a webhook (WEBHOOKS_PLAN Fase 1).
func syncWebhookDelivery(ctx context.Context, q *db.Queries, in AsyncRunInput, status, errMsg string) {
	if strings.TrimSpace(in.WebhookDeliveryID) == "" {
		return
	}
	id, err := uuid.Parse(in.WebhookDeliveryID)
	if err != nil {
		return
	}
	params := db.UpdateWebhookDeliveryStatusParams{
		ID:     id,
		Status: status,
	}
	if errMsg != "" {
		params.ErrorMessage = pgtype.Text{String: errMsg, Valid: true}
	}
	_, _ = q.UpdateWebhookDeliveryStatus(ctx, params)
}
