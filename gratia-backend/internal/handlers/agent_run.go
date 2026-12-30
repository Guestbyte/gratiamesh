package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/agents/memory"
	"gratia/internal/alerts"
	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
	"gratia/internal/llmgateway"
	"gratia/internal/observability"
	"gratia/internal/runstep"
	"gratia/internal/runtimeconfig"
	"gratia/internal/sandbox/workspace"
	"gratia/internal/tools"
	"gratia/internal/webhooks"

	"github.com/cloudwego/eino/schema"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/attribute"
)

type AgentRunRequest struct {
	SessionID     string   `json:"session_id,omitempty"`
	Message       string   `json:"message"`
	Stream        bool     `json:"stream,omitempty"`
	Async         bool     `json:"async,omitempty"`
	AttachmentIDs []string `json:"attachment_ids,omitempty"`
}

type AgentRunAsyncResponse struct {
	RunID     string `json:"run_id"`
	SessionID string `json:"session_id"`
	Status    string `json:"status"`
}

type AgentRunResponse struct {
	AgentIndicator  string            `json:"agent_indicator"`
	Response        string            `json:"response"`
	SessionID       string            `json:"session_id,omitempty"`
	ToolCalls       []schema.ToolCall `json:"tool_calls,omitempty"`
	CalledAgent     string            `json:"called_agent,omitempty"`
	CalledAgentName string            `json:"called_agent_name,omitempty"`
	ExecutionSteps  []runstep.Step    `json:"executionSteps,omitempty"`
}

// RunAgent handles POST /api/v1/agents/{id}/run. It is pure transport:
// parse the request, prepare the session and user message, then delegate
// to agentrun.Run. When the agent has stream_responses enabled, assistant
// text deltas are flushed as SSE frames; otherwise the client gets JSON.
func RunAgent(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req AgentRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	agent, err := queries.GetAgentByID(ctx, agentID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "agent not found")
		return
	}
	if !enforceChannelAgent(w, ctx, agentID) {
		return
	}
	if gateErr := runtimeconfig.Check(ctx); gateErr != nil {
		message := "runtime configuration unavailable"
		if errors.Is(gateErr, runtimeconfig.ErrExecutionDisabled) {
			message = "agent execution is disabled"
		}
		httpx.WriteError(w, http.StatusServiceUnavailable, message)
		return
	}

	userIDStr, _ := auth.CurrentUserID(ctx)
	userID, _ := uuid.Parse(userIDStr)

	// Mis Documentos (Q1.4): scope personal del usuario autenticado. La
	// lista se deriva SIEMPRE del owner autenticado (nunca del cliente),
	// por lo que un usuario no puede inyectar knowledge_ids ajenos.
	var extraUserKnowledgeIDs []uuid.UUID
	if userID != uuid.Nil {
		if err := knowledgesvc.BackfillMyDocumentsEmbeddings(ctx, uuid.NullUUID{UUID: userID, Valid: true}); err != nil {
			log.Printf("[handlers/agent_run] my documents embedding backfill: %v", err)
		}
		if ids, err := queries.ListKnowledgeOwnerIDs(ctx, uuid.NullUUID{UUID: userID, Valid: true}); err == nil {
			extraUserKnowledgeIDs = ids
		}
	}

	sessionID, err := resolveAgentSession(ctx, queries, req.SessionID, agentID)
	if err != nil {
		if errors.Is(err, errSessionForbidden) {
			httpx.WriteError(w, http.StatusForbidden, "forbidden")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx = observability.BindConversation(ctx, observability.Conversation{
		ThreadID:  sessionID.String(),
		SessionID: sessionID.String(),
		UserID:    userIDStr,
	})
	ctx = observability.WithResource(ctx, observability.Resource{
		Kind: "agent",
		ID:   agentID.String(),
		Name: agent.Name,
	})

	traceName := "agent.run"
	if agents.NormalizeAgentType(agent.AgentType) == agents.TypeSupervisor {
		traceName = "Supervisor chat: " + agent.Name
	}

	ctx, span := observability.StartSpan(ctx, "agent.run",
		attribute.String("langfuse.trace.name", traceName),
		attribute.String("langsmith.trace.name", traceName),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("langsmith.span.kind", "chain"),
		attribute.String("agent.id", agentID.String()),
		attribute.String("agent.indicator", agent.Indicator),
		attribute.String("agent.type", agent.AgentType),
		attribute.String("langfuse.observation.metadata.agent_type", agent.AgentType),
	)
	defer span.End()
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		observability.ForceFlush(flushCtx)
	}()

	ctx, usageAcc := llmgateway.WithUsageAccumulator(ctx)
	start := time.Now()

	if strings.TrimSpace(req.Message) != "" {
		observability.AnnotateObservationIO(span, req.Message, "")
	}

	if !agent.Enabled {
		httpx.WriteError(w, http.StatusForbidden, "agent disabled")
		return
	}
	if agents.NormalizeAgentType(agent.AgentType) == agents.TypeExternal {
		httpx.WriteError(w, http.StatusNotImplemented, "external agents are not executed in GratiaMesh yet")
		return
	}

	if userID != uuid.Nil {
		subjects := guardrails.Subjects{
			UserID:  userID,
			AgentID: uuid.NullUUID{UUID: agent.ID, Valid: true},
			LLMID:   agent.LLMID,
		}
		if !enforceTokenQuotas(w, ctx, queries, subjects, guardrails.EstimateInputTokens(req.Message)) {
			return
		}
	}

	// For streaming runs the headers must go out before we call Run(),
	// otherwise the client (RooCode, browser EventSource, curl) buffers
	// until the entire response is built. writeAgentStreamHeaders
	// also flushes a flusher when one is available.
	// Token deltas follow stream_responses. Execution steps can stream on
	// their own when show_execution_steps is on.
	tokenStream := req.Stream && agent.StreamResponses
	pol, _ := contextpolicy.Parse(agent.ContextPolicy)
	stepStream := req.Stream && (agent.ShowExecutionSteps || (pol != nil && pol.ProgressEnabled())) && !req.Async
	sse := tokenStream || stepStream

	// Durable HITL cannot block a sync request; force async when policy can park.
	forceAsync := req.Async || guardrails.HITLEnabled(agent.ToolHitl) || workspace.IsEnabled(agent.SandboxConfig)
	if forceAsync {
		if req.Async && sse {
			httpx.WriteError(w, http.StatusBadRequest, "async and stream cannot be used together")
			return
		}
		if userIDStr == "" {
			httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid user")
			return
		}
		runID, err := agentrun.ScheduleAsyncRun(ctx, queries, agentID, userID, sessionID, req.Message, req.AttachmentIDs)
		if err != nil {
			writeRunnerError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(AgentRunAsyncResponse{
			RunID:     runID.String(),
			SessionID: sessionID.String(),
			Status:    "pending",
		})
		return
	}

	if sse {
		writeAgentStreamHeaders(w)
	}

	store := memory.NewPostgresMessageStore(queries)
	_ = store.Append(ctx, sessionID, &schema.Message{
		Role:    schema.User,
		Content: req.Message,
	})
	if ids := chatmedia.ParseAttachmentIDs(req.AttachmentIDs); len(ids) > 0 {
		if mid := chatmedia.LastMessageIDForSession(ctx, queries, sessionID, "user"); mid != uuid.Nil {
			chatmedia.LinkAttachmentsToMessage(ctx, queries, sessionID, mid, ids)
		}
		tools.ArchiveSessionChatAttachments(ctx, queries, sessionID, ids)
	}

	runID := uuid.New()
	result, err := agentrun.Run(ctx, queries, agent, agentrun.Options{
		SessionID:             sessionID,
		RunID:                 runID,
		Store:                 store,
		Stream:                tokenStream,
		Emit:                  streamEmitFunc(w),
		EmitStep:              streamStepFunc(w, stepStream),
		StepLocale:            agentStepLocale(ctx, queries, userID, req.Message, r.Header.Get("Accept-Language")),
		ExtraUserKnowledgeIDs: extraUserKnowledgeIDs,
	})
	if err != nil {
		webhooks.EmitAgentRunFailed(ctx, queries, runID, agentID, err.Error(), "sync")
		alerts.MaybeAgentRunFailed(ctx, queries, runID, agentID, err.Error(), "sync")
		if sse && headersWritten(w) {
			// SSE error: emit a structured event the client can parse,
			// then close the stream with [DONE].
			_, _ = w.Write([]byte("event: error\ndata: " + jsonEscape(err.Error()) + "\n\n"))
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
			return
		}
		writeRunnerError(w, err)
		return
	}
	if result.GuardrailKind != "" {
		alerts.MaybeAgentGuardrailHit(ctx, queries, runID, agentID, result.GuardrailKind)
	}
	if result.CalledAgent != "" {
		attrs := []attribute.KeyValue{
			attribute.String("agent.called_subagent", result.CalledAgent),
			attribute.String("langfuse.observation.metadata.subagent_tool", result.CalledAgent),
			attribute.String("supervisor.decision", "delegate"),
		}
		if result.CalledAgentName != "" {
			delegatedTrace := traceName + " → " + result.CalledAgentName
			attrs = append(attrs,
				attribute.String("subagent.name", result.CalledAgentName),
				attribute.String("langfuse.observation.metadata.subagent_name", result.CalledAgentName),
				attribute.String("langfuse.observation.metadata.delegated_to", result.CalledAgentName),
			)
			span.SetAttributes(attribute.String("langfuse.trace.name", delegatedTrace))
		}
		span.SetAttributes(attrs...)
	} else if agents.NormalizeAgentType(agent.AgentType) == agents.TypeSupervisor {
		span.SetAttributes(attribute.String("supervisor.decision", "direct_reply"))
	}
	if result.Message != nil && strings.TrimSpace(result.Message.Content) != "" {
		observability.AnnotateObservationIO(span, req.Message, result.Message.Content)
	}
	if usageAcc != nil {
		observability.AnnotateSpanUsage(span, int(usageAcc.PromptTokens), int(usageAcc.CompletionTokens))
	}

	var tokensIn, tokensOut int32
	if usageAcc != nil {
		tokensIn = usageAcc.PromptTokens
		tokensOut = usageAcc.CompletionTokens
	}
	webhooks.EmitAgentRunCompletedSync(ctx, agentID, runID, "sync", tokensIn, tokensOut, time.Since(start).Milliseconds())
	{
		ans := ""
		if result.Message != nil {
			ans = result.Message.Content
		}
		var llmID uuid.UUID
		if agent.LLMID.Valid {
			llmID = agent.LLMID.UUID
		}
		audit.RecordChatAnswer(ctx, queries, audit.ChatAnswer{
			AgentID:    agent.ID,
			SessionID:  sessionID,
			LLMID:      llmID,
			Model:      agent.Indicator,
			AnswerText: ans,
			Citations:  result.Citations,
			Channel:    "app_sync",
		})
	}

	if userIDStr, err := auth.CurrentUserID(ctx); err == nil {
		if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
			var llmRow *db.GratiaLLM
			if agent.LLMID.Valid {
				if llm, llmErr := queries.GetLLMByID(ctx, agent.LLMID.UUID); llmErr == nil {
					llmRow = &llm
				}
			}
			statusCode := http.StatusOK
			var responsePreview string
			var toolRefs []activityToolRef
			if result.Message != nil {
				responsePreview = result.Message.Content
				for _, tc := range result.Message.ToolCalls {
					name := strings.TrimSpace(tc.Function.Name)
					if name == "" {
						continue
					}
					ref := activityToolRef{Name: name}
					if args := strings.TrimSpace(tc.Function.Arguments); args != "" {
						ref.Args = truncateForLog(args, 240)
					}
					toolRefs = append(toolRefs, ref)
					if len(toolRefs) >= 8 {
						break
					}
				}
			}
			extra := activityMetadata{
				UserPromptPreview: req.Message,
				UserAgent:         r.Header.Get("User-Agent"),
				ClientIP:          clientIPFromRequest(r),
			}
			if responsePreview != "" {
				extra.ResponsePreview = responsePreview
			}
			if len(toolRefs) > 0 {
				extra.ResponseToolCalls = toolRefs
			}
			if result.Message != nil && len(result.Message.ToolCalls) > 0 {
				extra.FinishReason = "tool_calls"
			} else if responsePreview != "" {
				extra.FinishReason = "stop"
			}
			logAgentRunUsage(ctx, userID, llmRow, agent, statusCode, int(time.Since(start).Milliseconds()), result.CalledAgent, result.CalledAgentName, usageAcc.PromptTokens, usageAcc.CompletionTokens, extra)
		}
	}

	// Streaming runs: if the runtime already emitted chunks via Emit, we
	// persist the final message and close. Otherwise we emit the final
	// assistant message as a single SSE frame so the client gets the response.
	if sse {
		if result.Message != nil {
			if shouldPersistAssistantMessage(result.Message) {
				_ = store.Append(context.Background(), sessionID, result.Message)
				persistAgentAssistantTelemetry(context.Background(), queries, sessionID, agent, usageAcc, start, result)
			}
			if !result.Streamed && result.Message.Content != "" {
				_, _ = w.Write([]byte("data: " + jsonEscape(result.Message.Content) + "\n\n"))
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		return
	}

	if result.Message != nil && shouldPersistAssistantMessage(result.Message) {
		_ = store.Append(ctx, sessionID, result.Message)
		persistAgentAssistantTelemetry(ctx, queries, sessionID, agent, usageAcc, start, result)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(AgentRunResponse{
		AgentIndicator:  result.AgentIndicator,
		Response:        result.Message.Content,
		SessionID:       sessionID.String(),
		ToolCalls:       result.ToolCalls,
		CalledAgent:     result.CalledAgent,
		CalledAgentName: result.CalledAgentName,
		ExecutionSteps:  result.ExecutionSteps,
	})
}

func persistAgentAssistantTelemetry(ctx context.Context, queries *db.Queries, sessionID uuid.UUID, agent db.GratiaAgent, usageAcc *llmgateway.UsageAccumulator, start time.Time, result agentrun.Result) {
	var tokensIn, tokensOut int32
	if usageAcc != nil {
		tokensIn = usageAcc.PromptTokens
		tokensOut = usageAcc.CompletionTokens
	}
	knowledges := chatmedia.ResolveKnowledgeHits(ctx, queries, knowledgeHitsForPersist(result))
	if len(knowledges) == 0 && len(result.KnowledgeIDs) > 0 {
		knowledges = chatmedia.ResolveKnowledgeRefs(ctx, queries, result.KnowledgeIDs)
	}
	var subagents []map[string]string
	if result.CalledAgent != "" || result.CalledAgentName != "" {
		name := result.CalledAgentName
		if name == "" {
			name = result.CalledAgent
		}
		subagents = []map[string]string{{
			"id":   result.CalledAgent,
			"name": name,
		}}
	}
	meta := assistantRunMetaForAgent(ctx, queries, agent)
	meta.ExecutionSteps = runstep.Meta(result.ExecutionSteps)
	meta.Citations = citationsForPersist(ctx, queries, result)
	meta.QuoteClaims = quoteClaimsForPersist(result)
	chatmedia.SetLastAssistantTelemetry(ctx, queries, sessionID, tokensIn, tokensOut, int32(time.Since(start).Milliseconds()), knowledges, subagents, toolExecutionsForPersist(result), meta)
}

func assistantRunMetaForAgent(ctx context.Context, queries *db.Queries, agent db.GratiaAgent) chatmedia.AssistantRunMeta {
	meta := chatmedia.AssistantRunMeta{AgentUsed: agent.Name}
	if !agent.LLMID.Valid {
		return meta
	}
	llm, err := queries.GetLLMByID(ctx, agent.LLMID.UUID)
	if err != nil {
		return meta
	}
	meta.ModelUsed = llmgateway.ModelLabel(llm.Provider, llm.ModelName, llm.Name)
	if effort := llmgateway.EffectiveReasoningEffort(agent.ReasoningEffort, llm.ReasoningEffort); effort != nil {
		meta.ReasoningEffort = *effort
	}
	return meta
}

func assistantRunMetaForLLM(llm db.GratiaLLM) chatmedia.AssistantRunMeta {
	meta := chatmedia.AssistantRunMeta{ModelUsed: llmgateway.ModelLabel(llm.Provider, llm.ModelName, llm.Name)}
	if llm.ReasoningEffort.Valid {
		if v := strings.TrimSpace(llm.ReasoningEffort.String); v != "" {
			meta.ReasoningEffort = v
		}
	}
	return meta
}

func toolExecutionsForPersist(result agentrun.Result) []map[string]string {
	if len(result.ToolExecutions) == 0 {
		return nil
	}
	inputs := make([]chatmedia.ToolExecutionInput, len(result.ToolExecutions))
	for i, h := range result.ToolExecutions {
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

func knowledgeHitsForPersist(result agentrun.Result) []chatmedia.KnowledgeHitInput {
	if len(result.KnowledgeHits) == 0 {
		return nil
	}
	out := make([]chatmedia.KnowledgeHitInput, len(result.KnowledgeHits))
	for i, h := range result.KnowledgeHits {
		out[i] = chatmedia.KnowledgeHitInput{
			ID:        h.ID,
			Chunks:    h.Chunks,
			BestScore: h.BestScore,
			Via:       h.Via,
		}
	}
	return out
}

func citationsForPersist(ctx context.Context, queries *db.Queries, result agentrun.Result) []map[string]string {
	if len(result.Citations) == 0 {
		return nil
	}
	in := make([]chatmedia.CitationInput, len(result.Citations))
	for i, c := range result.Citations {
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
	return chatmedia.ResolveCitations(ctx, queries, in)
}

func quoteClaimsForPersist(result agentrun.Result) []map[string]any {
	if len(result.QuoteClaims) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(result.QuoteClaims))
	for _, c := range result.QuoteClaims {
		m := map[string]any{
			"quote":    c.Quote,
			"verified": c.Verified,
		}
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

// writeAgentStreamHeaders sets the SSE response headers and writes a
// flusher-compatible header. Safe to call when req.Stream=false: it is
// a no-op (the headers are only sent when req.Stream=true).
func writeAgentStreamHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

// headersWritten is a tiny helper used by the streaming path: when
// SSE headers are out, a subsequent error must not switch to JSON.
func headersWritten(w http.ResponseWriter) bool {
	return w.Header().Get("Content-Type") == "text/event-stream"
}

// streamEmitFunc returns a callback suitable for agentrun.Options.Emit
// when the client wants SSE. Each assistant delta is forwarded as a
// `data: {content}` frame, flushed immediately. Returns nil when the
// request didn't opt into streaming.
func streamEmitFunc(w http.ResponseWriter) func(*schema.Message) {
	if w.Header().Get("Content-Type") != "text/event-stream" {
		return nil
	}
	f, _ := w.(http.Flusher)
	return func(m *schema.Message) {
		if m == nil {
			return
		}
		// Skip non-Assistant events: tool messages have their own
		// stream of content but the legacy SSE protocol only renders
		// Assistant text deltas. Tool calls (tool_calls field) and the
		// final message are surfaced via ToolCalls/Response on the
		// final AgentRunResponse (sent by the JSON path) — but in SSE
		// mode there's no JSON; the [DONE] frame signals end of stream.
		if m.Role != schema.Assistant {
			return
		}
		if m.Content == "" {
			return
		}
		_, _ = w.Write([]byte("data: " + jsonEscape(m.Content) + "\n\n"))
		if f != nil {
			f.Flush()
		}
	}
}

func streamStepFunc(w http.ResponseWriter, enabled bool) func(runstep.Step) {
	if !enabled || w.Header().Get("Content-Type") != "text/event-stream" {
		return nil
	}
	f, _ := w.(http.Flusher)
	return func(step runstep.Step) {
		raw, err := json.Marshal(step)
		if err != nil {
			return
		}
		_, _ = w.Write([]byte("event: step\ndata: " + string(raw) + "\n\n"))
		if f != nil {
			f.Flush()
		}
	}
}

func agentStepLocale(ctx context.Context, queries *db.Queries, userID uuid.UUID, message, acceptLanguage string) string {
	pref := ""
	if userID != uuid.Nil && queries != nil {
		if user, err := queries.GetUserByID(ctx, userID); err == nil && len(user.Preferences) > 0 {
			var prefs struct {
				Locale string `json:"locale"`
			}
			if json.Unmarshal(user.Preferences, &prefs) == nil {
				pref = prefs.Locale
			}
		}
	}
	return runstep.ResolveLocale(message, pref, acceptLanguage)
}

// resolveAgentSession parses an incoming session_id or creates a chat_sessions
// row. The returned id is always a row that exists: CreateChatSession assigns
// its own primary key and does not honor a client id.
func resolveAgentSession(ctx context.Context, queries *db.Queries, raw string, agentID uuid.UUID) (uuid.UUID, error) {
	if raw != "" {
		requested, err := uuid.Parse(raw)
		if err != nil {
			return uuid.Nil, errInvalidSessionID
		}
		sess, err := queries.GetChatSessionByID(ctx, requested)
		if err == nil {
			userIDStr, err := auth.CurrentUserID(ctx)
			if err != nil {
				return uuid.Nil, errSessionForbidden
			}
			userID, err := uuid.Parse(userIDStr)
			if err != nil {
				return uuid.Nil, errInvalidSessionID
			}
			if sess.UserID != userID {
				return uuid.Nil, errSessionForbidden
			}
			return adoptedSessionID(requested, sess.ID, true), nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, err
		}
	}

	userIDStr, _ := auth.CurrentUserID(ctx)
	var userID uuid.UUID
	if userIDStr != "" {
		userID, _ = uuid.Parse(userIDStr)
	}
	sess, err := queries.CreateChatSession(ctx, db.CreateChatSessionParams{
		UserID:   userID,
		AgentID:  uuid.NullUUID{UUID: agentID, Valid: true},
		Metadata: []byte("{}"),
	})
	if err != nil {
		return uuid.Nil, err
	}
	requested, _ := uuid.Parse(raw)
	return adoptedSessionID(requested, sess.ID, false), nil
}

// adoptedSessionID picks the chat_sessions primary key the rest of the run
// must use. A client id that was not inserted cannot be returned: message
// reads then 404 and the transcript is written against a missing row.
func adoptedSessionID(requested, stored uuid.UUID, found bool) uuid.UUID {
	if found {
		return requested
	}
	return stored
}

var errInvalidSessionID = errors.New("invalid session_id")
var errSessionForbidden = errors.New("session forbidden")

func writeRunnerError(w http.ResponseWriter, err error) {
	msg := err.Error()
	if strings.Contains(msg, "provider") && strings.Contains(msg, "is disabled") {
		httpx.WriteError(w, http.StatusServiceUnavailable, "LLM provider is disabled. Re-enable it under Build → Models → Providers.")
		return
	}
	switch {
	case errors.Is(err, agentrun.ErrEmbedderUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "embedding service unavailable; check Bifrost/LiteLLM for RAG")
	case errors.Is(err, agentrun.ErrExternalAgent):
		httpx.WriteError(w, http.StatusNotImplemented, "external agents are not executed in GratiaMesh yet")
	case errors.Is(err, llmgateway.ErrUpstreamEmptyCompletion), errors.Is(err, agentrun.ErrLLMUpstream), errors.Is(err, agentrun.ErrEmptyCompletion):
		// Known flaky OpenRouter/Gemini tool completions — surface as 502, not opaque 500.
		httpx.WriteError(w, http.StatusBadGateway, "LLM upstream returned an empty error completion; retry or switch the assistant model")
	default:
		httpx.WriteInternalError(w, "handlers/agent_run", err)
	}
}

func shouldPersistAssistantMessage(msg *schema.Message) bool {
	if msg == nil {
		return false
	}
	if len(msg.ToolCalls) > 0 {
		return true
	}
	return strings.TrimSpace(msg.Content) != ""
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// GetAgentRun handles GET /api/v1/agent-runs/{id} for async run status polling.
func GetAgentRun(w http.ResponseWriter, r *http.Request) {
	if _, err := authenticatedRunUserID(r); err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	runID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	queries := db.New(db.Pool)
	run, err := queries.GetAgentRunByID(r.Context(), runID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "run not found")
		return
	}
	if !authorizeRunRead(w, r, run, "agent_run.read_other") {
		return
	}
	out := map[string]any{
		"user_id":      run.UserID,
		"id":           run.ID,
		"agent_id":     run.AgentID,
		"status":       run.Status,
		"input":        json.RawMessage(run.Input),
		"output":       json.RawMessage(run.Output),
		"tokens_in":    run.TokensIn,
		"tokens_out":   run.TokensOut,
		"error":        run.Error,
		"started_at":   run.StartedAt,
		"completed_at": run.CompletedAt,
		"created_at":   run.CreatedAt,
	}
	if pending := pendingHITLForRun(r.Context(), queries, run.ID); len(pending) > 0 {
		out["pending_approvals"] = pending
	}
	if err := addRunCost(r.Context(), run.ID, out); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_run", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
