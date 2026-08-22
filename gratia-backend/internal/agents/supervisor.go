package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"gratia/internal/agents/memory"
	"gratia/internal/guardrails"
	"gratia/internal/llmgateway"
	"gratia/internal/observability"
	"gratia/internal/retrieval"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

type ToolFunc func(ctx context.Context, args json.RawMessage) (string, error)

type Tool struct {
	Name        string
	Description string
	Parameters  map[string]interface{}
	Run         ToolFunc
}

type SupervisorConfig struct {
	AgentID      uuid.UUID
	AgentName    string
	SystemPrompt string
	Tools        []Tool
	SubAgents    map[string]*SubAgent
	MessageStore memory.Store
	Retriever    *retrieval.EinoHybridRetriever
	ChatModel    model.ToolCallingChatModel
	// RagMode controls pre-inject retrieval (always / tool_only / auto).
	RagMode string
	// MaxToolIters caps ReAct-style tool rounds on leaf agents (default 10).
	// Prefer RunBudget.MaxToolRounds when set; this field is a legacy override.
	MaxToolIters int
	// RunBudget enforces G1.6 spend_cap / max_retries during the run (nil = defaults only).
	RunBudget *guardrails.RunBudget
	// RequireRAGCitation forces a refusal when KnowledgeHits are empty after the run.
	RequireRAGCitation bool
}

type SubAgent struct {
	Indicator string
	Name      string
	Prompt    string
	Run       func(ctx context.Context, messages []*schema.Message) (*schema.Message, error)
}

type SupervisorGraph struct {
	config SupervisorConfig
}

func NewSupervisorGraph(config SupervisorConfig) *SupervisorGraph {
	return &SupervisorGraph{config: config}
}

type SupervisorInput struct {
	SessionID uuid.UUID
	UserQuery string
}

type SupervisorOutput struct {
	Message         *schema.Message
	ToolCalls       []schema.ToolCall
	CalledAgent     string
	CalledAgentName string
	KnowledgeIDs    []string
	KnowledgeHits   []KnowledgeHit
	// GuardrailKind is set when the run was stopped or rewritten by a guardrail
	// (spend_cap, max_retries, require_rag_citation).
	GuardrailKind string
}

func (g *SupervisorGraph) Invoke(ctx context.Context, input SupervisorInput) (*SupervisorOutput, error) {
	msgs, err := g.config.MessageStore.GetMessages(ctx, input.SessionID, 20)
	if err != nil {
		return nil, fmt.Errorf("load memory: %w", err)
	}

	// Observability: playground agent path enriches attachments via
	// chatmedia.EnrichEinoMessage; if images never reach UserInputMultiContent
	// the model often replies "I cannot see the image".
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m == nil || m.Role != schema.User {
			continue
		}
		if n := len(m.UserInputMultiContent); n > 0 {
			images := 0
			for _, p := range m.UserInputMultiContent {
				if p.Type == schema.ChatMessagePartTypeImageURL && p.Image != nil {
					images++
				}
			}
			log.Printf("[agents/supervisor] multimodal agent=%s user_parts=%d image_parts=%d",
				g.config.AgentID, n, images)
		}
		break
	}

	// User turn is persisted by the handler (with optional vision attachments).
	if strings.TrimSpace(input.UserQuery) != "" {
		msgs = append(msgs, &schema.Message{
			Role:    schema.User,
			Content: input.UserQuery,
		})
	}

	if g.config.SystemPrompt != "" {
		sys := &schema.Message{
			Role:    schema.System,
			Content: g.config.SystemPrompt,
		}
		msgs = append([]*schema.Message{sys}, msgs...)
	}

	retrievalQuery := strings.TrimSpace(input.UserQuery)
	if retrievalQuery == "" {
		for i := len(msgs) - 1; i >= 0; i-- {
			if msgs[i].Role == schema.User && strings.TrimSpace(msgs[i].Content) != "" {
				retrievalQuery = msgs[i].Content
				break
			}
		}
	}

	if g.config.Retriever != nil && retrievalQuery != "" && ShouldPreInjectRAG(g.config.RagMode, retrievalQuery) {
		retrieveCtx, retrieveSpan := observability.StartSpan(ctx, "retriever.hybrid",
			attribute.String("langfuse.trace.name", "retriever.hybrid"),
			attribute.String("langsmith.trace.name", "retriever.hybrid"),
			attribute.String("langfuse.observation.type", "span"),
			attribute.String("langsmith.span.kind", "retriever"),
			attribute.String("agent.id", g.config.AgentID.String()),
			attribute.Int("retriever.query_chars", len(retrievalQuery)),
		)
		docs, err := g.config.Retriever.Retrieve(retrieveCtx, retrievalQuery)
		switch {
		case err != nil:
			retrieveSpan.RecordError(err)
			log.Printf("[agents/supervisor] retrieval failed agent=%s query_chars=%d: %v",
				g.config.AgentID, len(retrievalQuery), err)
		case len(docs) == 0:
			retrieveSpan.SetAttributes(attribute.Int("retriever.docs", 0))
			log.Printf("[agents/supervisor] retrieval returned 0 chunks agent=%s query_chars=%d",
				g.config.AgentID, len(retrievalQuery))
		default:
			knowledgeIDs := make(map[string]int, 4)
			totalChars := 0
			for _, d := range docs {
				if d == nil {
					continue
				}
				totalChars += len(d.Content)
				if id, ok := knowledgeIDFromDocMeta(d); ok {
					knowledgeIDs[id]++
				}
			}
			retrieveSpan.SetAttributes(
				attribute.Int("retriever.docs", len(docs)),
				attribute.Int("retriever.context_chars", totalChars),
			)
			observability.AnnotateObservationIO(retrieveSpan, retrievalQuery, fmt.Sprintf("docs=%d knowledge_ids=%v", len(docs), knowledgeIDs))
			// Attribute only collections with strong semantic signal — not every
			// weak RRF/trigram hit across all linked knowledges.
			RecordKnowledgeDocs(ctx, docs, KnowledgeViaPreinject, MinVectorScorePreinject)
			log.Printf("[agents/supervisor] retrieval ok agent=%s query_chars=%d docs=%d context_chars=%d knowledge_ids=%v attributed=%v",
				g.config.AgentID, len(retrievalQuery), len(docs), totalChars, knowledgeIDs, RunTraceFromContext(ctx).KnowledgeIDsCopy())
			ctxText := "Retrieved context:\n"
			for _, d := range docs {
				ctxText += "- " + d.Content + "\n"
			}
			msgs = append(msgs, &schema.Message{
				Role:    schema.System,
				Content: ctxText,
			})
		}
		retrieveSpan.End()
	}

	var out *SupervisorOutput
	var invokeErr error
	if g.config.ChatModel != nil {
		if len(g.config.SubAgents) > 0 {
			out, invokeErr = g.invokeWithRouting(ctx, msgs, retrievalQuery)
		} else {
			out, invokeErr = g.invokeLeaf(ctx, msgs)
		}
	} else {
		out = &SupervisorOutput{
			Message: &schema.Message{
				Role:    schema.Assistant,
				Content: "No LLM configured for this agent.",
			},
		}
	}
	if invokeErr != nil {
		return nil, invokeErr
	}
	if out != nil {
		if hits := RunTraceFromContext(ctx).KnowledgeHitsCopy(); len(hits) > 0 {
			ids := make([]string, len(hits))
			for i, h := range hits {
				ids[i] = h.ID
			}
			out.KnowledgeIDs = ids
			out.KnowledgeHits = hits
		}
		applyRequireRAGCitation(out, g.config.RequireRAGCitation)
	}
	return out, nil
}

func applyRequireRAGCitation(out *SupervisorOutput, require bool) {
	if out == nil || !require {
		return
	}
	d := guardrails.CheckRequireRAGCitation(guardrails.CitationCheckInput{
		Require:    true,
		HitCount:   len(out.KnowledgeHits),
		MinSources: 1,
	})
	if d.Allow {
		return
	}
	guardrails.IncKindBlock(guardrails.KindRequireRAGCitation)
	out.GuardrailKind = guardrails.KindRequireRAGCitation
	out.ToolCalls = nil
	out.Message = &schema.Message{
		Role:    schema.Assistant,
		Content: guardrails.CitationRefusalMessage(d.Message),
	}
}

func (g *SupervisorGraph) effectiveRunBudget() *guardrails.RunBudget {
	b := g.config.RunBudget
	if b == nil && g.config.MaxToolIters > 0 {
		// Legacy MaxToolIters-only configs: treat as explicit tool-round cap.
		return &guardrails.RunBudget{MaxToolRounds: g.config.MaxToolIters, ToolRoundsSet: true}
	}
	if b != nil && !b.ToolRoundsSet && g.config.MaxToolIters > 0 {
		cp := *b
		cp.MaxToolRounds = g.config.MaxToolIters
		cp.ToolRoundsSet = true
		return &cp
	}
	return b
}

func usedTokensFromCtx(ctx context.Context) int64 {
	acc := llmgateway.UsageAccumulatorFromContext(ctx)
	if acc == nil {
		return 0
	}
	return int64(acc.PromptTokens) + int64(acc.CompletionTokens)
}

func guardrailStopOutput(kind string, d guardrails.Decision) *SupervisorOutput {
	guardrails.IncKindBlock(kind)
	msg := guardrails.FormatRunStopMessage(kind, d)
	return &SupervisorOutput{
		Message: &schema.Message{
			Role:    schema.Assistant,
			Content: msg,
		},
		GuardrailKind: kind,
	}
}

// generateChecked runs one ChatModel.Generate after max_llm_calls / spend_cap checks.
// llmCalls is the number of Generate calls already completed before this one.
func (g *SupervisorGraph) generateChecked(ctx context.Context, msgs []*schema.Message, budget *guardrails.RunBudget, llmCalls int) (*schema.Message, *SupervisorOutput, error) {
	if d := guardrails.CheckMaxLLMCalls(budget, llmCalls); !d.Allow {
		return nil, guardrailStopOutput(guardrails.KindMaxRetries, d), nil
	}
	if d := guardrails.CheckSpendCap(budget, usedTokensFromCtx(ctx)); !d.Allow {
		return nil, guardrailStopOutput(guardrails.KindSpendCap, d), nil
	}
	resp, err := g.config.ChatModel.Generate(ctx, msgs)
	if err != nil {
		return nil, nil, fmt.Errorf("model generate: %w", err)
	}
	if d := guardrails.CheckSpendCap(budget, usedTokensFromCtx(ctx)); !d.Allow {
		// Cap crossed by this call: keep a forced message (do not continue tool loop).
		return nil, guardrailStopOutput(guardrails.KindSpendCap, d), nil
	}
	return resp, nil, nil
}

func (g *SupervisorGraph) invokeWithRouting(ctx context.Context, msgs []*schema.Message, userQuery string) (*SupervisorOutput, error) {
	supervisorName := strings.TrimSpace(g.config.AgentName)
	if supervisorName == "" {
		supervisorName = "supervisor"
	}

	routeCtx, routeSpan := observability.StartSpan(ctx, "Supervisor: routing decision",
		attribute.String("langfuse.trace.name", "Supervisor: "+supervisorName),
		attribute.String("langsmith.trace.name", "Supervisor: routing decision"),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("langsmith.span.kind", "chain"),
		attribute.String("supervisor.name", supervisorName),
		attribute.String("supervisor.available_subagents", subAgentSummary(g.config.SubAgents)),
	)
	defer routeSpan.End()

	if userQuery != "" {
		observability.AnnotateObservationIO(routeSpan, userQuery, "")
	}

	budget := g.effectiveRunBudget()
	resp, stop, err := g.generateChecked(routeCtx, msgs, budget, 0)
	if err != nil {
		routeSpan.RecordError(err)
		return nil, err
	}
	if stop != nil {
		routeSpan.SetAttributes(attribute.String("supervisor.decision", "guardrail_stop"))
		return stop, nil
	}

	if len(resp.ToolCalls) > 0 {
		tc := resp.ToolCalls[0]
		routeSpan.SetAttributes(
			attribute.String("supervisor.decision", "delegate"),
			attribute.String("supervisor.selected_tool", tc.Function.Name),
		)
		observability.AnnotateObservationIO(routeSpan, userQuery, tc.Function.Arguments)
		return g.handleToolCalls(routeCtx, resp, msgs, budget, 1, 0)
	}

	routeSpan.SetAttributes(attribute.String("supervisor.decision", "direct_reply"))
	if resp != nil && strings.TrimSpace(resp.Content) != "" {
		observability.AnnotateObservationIO(routeSpan, userQuery, resp.Content)
	}
	return &SupervisorOutput{Message: resp}, nil
}

func subAgentSummary(subAgents map[string]*SubAgent) string {
	if len(subAgents) == 0 {
		return ""
	}
	parts := make([]string, 0, len(subAgents))
	for toolName, sub := range subAgents {
		name := strings.TrimSpace(sub.Name)
		if name == "" {
			name = sub.Indicator
		}
		parts = append(parts, name+" ["+toolName+"]")
	}
	return strings.Join(parts, "; ")
}

func (g *SupervisorGraph) invokeLeaf(ctx context.Context, msgs []*schema.Message) (*SupervisorOutput, error) {
	budget := g.effectiveRunBudget()
	history := append([]*schema.Message(nil), msgs...)
	llmCalls := 0
	toolRounds := 0
	emptyNudged := false

	for {
		resp, stop, err := g.generateChecked(ctx, history, budget, llmCalls)
		if err != nil {
			return nil, err
		}
		if stop != nil {
			return stop, nil
		}
		llmCalls++

		if len(resp.ToolCalls) == 0 {
			if strings.TrimSpace(resp.Content) != "" {
				return &SupervisorOutput{Message: resp}, nil
			}
			// After tools: nudge / summarize tool results (parallel batches often go blank).
			if toolRounds > 0 {
				return g.recoverEmptyAfterTools(ctx, history, budget, llmCalls)
			}
			// First turn empty with no tools: some models (e.g. Gemini) occasionally
			// return a blank completion for simple asks. Nudge once then continue.
			if !emptyNudged {
				emptyNudged = true
				history = append(history, &schema.Message{
					Role:    schema.User,
					Content: emptyFirstTurnNudge,
				})
				continue
			}
			return &SupervisorOutput{Message: &schema.Message{
				Role:    schema.Assistant,
				Content: "No pude generar una respuesta. Inténtalo de nuevo o reformula la pregunta.",
			}}, nil
		}

		if d := guardrails.CheckMaxToolRounds(budget, toolRounds); !d.Allow {
			return guardrailStopOutput(guardrails.KindMaxRetries, d), nil
		}

		out, newHistory, err := g.executeToolRound(ctx, resp, history)
		if err != nil {
			return nil, err
		}
		toolRounds++
		if out.CalledAgent != "" {
			out.ToolCalls = nil
			return out.SupervisorOutput, nil
		}
		if !out.toolExecuted {
			// Model asked for unknown tools — surface the assistant message.
			out.ToolCalls = nil
			return out.SupervisorOutput, nil
		}
		history = newHistory
		// Loop: next Generate consumes tool results (counts toward max_llm_calls).
	}
}

const emptyFirstTurnNudge = "Your previous reply was empty. Answer the user now. If arithmetic is needed, call the `add` tool. If posts are needed, call `fetch_post` (one or more times). Then give a short final answer."

const emptyAfterToolsNudge = "Using only the tool results above, answer the user briefly in plain language. Do not call tools again."

func (g *SupervisorGraph) recoverEmptyAfterTools(ctx context.Context, history []*schema.Message, budget *guardrails.RunBudget, llmCalls int) (*SupervisorOutput, error) {
	nudgeHistory := append(append([]*schema.Message(nil), history...), &schema.Message{
		Role:    schema.User,
		Content: emptyAfterToolsNudge,
	})
	resp, stop, err := g.generateChecked(ctx, nudgeHistory, budget, llmCalls)
	if err != nil {
		return &SupervisorOutput{Message: &schema.Message{
			Role:    schema.Assistant,
			Content: summarizeToolMessages(history),
		}}, nil
	}
	if stop != nil {
		return stop, nil
	}
	if resp != nil && len(resp.ToolCalls) == 0 && strings.TrimSpace(resp.Content) != "" {
		return &SupervisorOutput{Message: resp}, nil
	}
	return &SupervisorOutput{Message: &schema.Message{
		Role:    schema.Assistant,
		Content: summarizeToolMessages(history),
	}}, nil
}

func summarizeToolMessages(history []*schema.Message) string {
	var b strings.Builder
	b.WriteString("Tool results:\n")
	n := 0
	for _, m := range history {
		if m == nil || m.Role != schema.Tool {
			continue
		}
		n++
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = "tool"
		}
		b.WriteString("- ")
		b.WriteString(name)
		b.WriteString(": ")
		b.WriteString(truncateForTelemetry(m.Content, 800))
		b.WriteByte('\n')
	}
	if n == 0 {
		return "Tools ran but the model returned no final answer. Try asking again."
	}
	return strings.TrimRight(b.String(), "\n")
}

type toolRoundResult struct {
	*SupervisorOutput
	toolExecuted bool
}

func (g *SupervisorGraph) executeToolRound(ctx context.Context, resp *schema.Message, baseHistory []*schema.Message) (*toolRoundResult, []*schema.Message, error) {
	output := &SupervisorOutput{
		Message:   resp,
		ToolCalls: resp.ToolCalls,
	}
	history := append(append([]*schema.Message(nil), baseHistory...), resp)
	toolExecuted := false

	for _, tc := range resp.ToolCalls {
		toolName := tc.Function.Name
		args := tc.Function.Arguments

		if sub, ok := g.config.SubAgents[toolName]; ok {
			displayName := strings.TrimSpace(sub.Name)
			if displayName == "" {
				displayName = sub.Indicator
			}

			spanName := "Delegate → " + displayName
			delegateCtx, span := observability.StartSpan(ctx, spanName,
				attribute.String("langfuse.trace.name", spanName),
				attribute.String("langsmith.trace.name", spanName),
				attribute.String("langfuse.observation.type", "span"),
				attribute.String("langsmith.span.kind", "chain"),
				attribute.String("subagent.tool", toolName),
				attribute.String("subagent.name", displayName),
				attribute.String("subagent.indicator", sub.Indicator),
				attribute.String("langfuse.observation.metadata.subagent_name", displayName),
				attribute.String("langfuse.observation.metadata.subagent_tool", toolName),
			)

			output.CalledAgent = toolName
			output.CalledAgentName = displayName

			var query string
			_ = json.Unmarshal([]byte(args), &struct{ Query *string }{Query: &query})
			if query == "" {
				query = "execute"
			}
			observability.AnnotateObservationIO(span, query, "")

			subResp, err := sub.Run(delegateCtx, []*schema.Message{{
				Role:    schema.User,
				Content: query,
			}})
			if err != nil {
				span.RecordError(err)
				span.End()
				return nil, nil, fmt.Errorf("sub-agent %s (%s): %w", displayName, toolName, err)
			}
			if subResp != nil && strings.TrimSpace(subResp.Content) != "" {
				observability.AnnotateObservationIO(span, query, subResp.Content)
			}
			span.End()
			output.Message = subResp
			return &toolRoundResult{SupervisorOutput: output, toolExecuted: true}, history, nil
		}

		for _, t := range g.config.Tools {
			if t.Name != toolName {
				continue
			}
			toolCtx, toolSpan := observability.StartSpan(ctx, "tool."+toolName,
				attribute.String("langfuse.trace.name", "tool."+toolName),
				attribute.String("langsmith.trace.name", "tool."+toolName),
				attribute.String("langfuse.observation.type", "tool"),
				attribute.String("langsmith.span.kind", "tool"),
				attribute.String("gen_ai.tool.name", toolName),
			)
			threshold := guardrails.EffectiveDoomLoopThreshold(g.effectiveRunBudget())
			if trace := RunTraceFromContext(ctx); trace != nil {
				if blocked, synthetic := trace.CheckDoomLoop(toolName, args, threshold); blocked {
					guardrails.IncDoomLoopDetected()
					RecordToolExecution(toolCtx, ToolExecutionHit{
						Name:   toolName,
						Args:   args,
						Result: truncateForTelemetry(synthetic, 500),
					})
					observability.AnnotateObservationIO(toolSpan, args, synthetic)
					toolSpan.End()
					history = append(history, &schema.Message{
						Role:       schema.Tool,
						Content:    synthetic,
						ToolCallID: tc.ID,
						Name:       toolName,
					})
					toolExecuted = true
					break
				}
			}
			observability.AnnotateObservationIO(toolSpan, args, "")
			result, err := t.Run(toolCtx, json.RawMessage(args))
			if err != nil {
				toolSpan.RecordError(err)
				toolSpan.End()
				return nil, nil, fmt.Errorf("tool %s: %w", toolName, err)
			}
			RecordToolExecution(toolCtx, ToolExecutionHit{
				Name:   toolName,
				Args:   args,
				Result: truncateForTelemetry(result, 500),
			})
			observability.AnnotateObservationIO(toolSpan, args, result)
			toolSpan.End()
			history = append(history, &schema.Message{
				Role:       schema.Tool,
				Content:    result,
				ToolCallID: tc.ID,
				Name:       toolName,
			})
			toolExecuted = true
			break
		}
	}

	return &toolRoundResult{SupervisorOutput: output, toolExecuted: toolExecuted}, history, nil
}

// handleToolCalls executes one tool batch and, when local tools ran, one follow-up
// Generate (supervisor routing path). Leaf ReAct uses executeToolRound + invokeLeaf loop.
func (g *SupervisorGraph) handleToolCalls(ctx context.Context, resp *schema.Message, baseHistory []*schema.Message, budget *guardrails.RunBudget, llmCalls, toolRounds int) (*SupervisorOutput, error) {
	if len(resp.ToolCalls) == 0 {
		return &SupervisorOutput{Message: resp}, nil
	}
	if d := guardrails.CheckMaxToolRounds(budget, toolRounds); !d.Allow {
		return guardrailStopOutput(guardrails.KindMaxRetries, d), nil
	}
	round, history, err := g.executeToolRound(ctx, resp, baseHistory)
	if err != nil {
		return nil, err
	}
	if round.CalledAgent != "" || !round.toolExecuted {
		return round.SupervisorOutput, nil
	}
	if g.config.ChatModel == nil {
		return round.SupervisorOutput, nil
	}
	final, stop, err := g.generateChecked(ctx, history, budget, llmCalls)
	if err != nil {
		return nil, fmt.Errorf("model after tools: %w", err)
	}
	if stop != nil {
		return stop, nil
	}
	round.Message = final
	round.ToolCalls = nil
	return round.SupervisorOutput, nil
}

// knowledgeIDFromDocMeta extracts the knowledge_id from a retriever document
// metadata map (set by internal/retrieval/eino_adapter.go). Returns
// ("", false) when the doc has no metadata or no recognisable id. Used by
// the retrieval logging block above to report which knowledges contributed
// chunks to the prompt.
func truncateForTelemetry(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func knowledgeIDFromDocMeta(d *schema.Document) (string, bool) {
	if d == nil || d.MetaData == nil {
		return "", false
	}
	v, ok := d.MetaData["knowledge_id"]
	if !ok {
		return "", false
	}
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return "", false
		}
		return s, true
	case fmt.Stringer:
		s := strings.TrimSpace(x.String())
		if s == "" {
			return "", false
		}
		return s, true
	}
	return "", false
}
