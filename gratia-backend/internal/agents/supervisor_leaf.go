package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/guardrails"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"
	"gratia/internal/observability"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"go.opentelemetry.io/otel/attribute"
)

const consecutiveEmptyToolRoundsLimit = 3

// consecutiveSearchOnlyRoundsLimit bounds rounds that only call search_knowledge
// (even with varied queries and non-empty hits). Legitimate multi-hop RAG uses <= 3.
const consecutiveSearchOnlyRoundsLimit = 5

const emptyLookupsSynthesisHint = "Several consecutive lookups returned no matching records or sources. The results already retrieved are available above, and the final answer can be written from them now. If the requested entity or information was not found, the answer states that clearly without inventing or estimating values."

const repeatedSearchSynthesisHint = "Several consecutive knowledge searches have already been performed. The results already retrieved are available above, and the final answer can be written from them now. If a requested entity was not found, the answer states that clearly without inventing or estimating values."

const maxToolRoundsSynthesisHint = "The tool call limit for this turn has been reached. The results already retrieved are available above, and the final answer can be written from them now. If a requested entity or record was not found, the answer states that clearly without inventing or estimating values."

func (g *SupervisorGraph) invokeLeaf(ctx context.Context, msgs []*schema.Message) (leafOut *SupervisorOutput, leafErr error) {
	budget := g.effectiveRunBudget()
	maxToolRounds := guardrails.EffectiveMaxToolRounds(budget)
	history := append([]*schema.Message(nil), msgs...)
	llmCalls := 0
	toolRounds := 0
	defer func() {
		if leafOut != nil && leafOut.ToolRounds == 0 {
			leafOut.ToolRounds = toolRounds
		}
	}()
	consecutiveEmptyRounds := 0
	consecutiveSearchOnlyRounds := 0
	emptyNudged := false
	finalHint := ""

	for {
		var (
			resp *schema.Message
			stop *SupervisorOutput
			err  error
		)
		if finalHint != "" {
			synthHistory := append(append([]*schema.Message(nil), history...), &schema.Message{
				Role:    schema.User,
				Content: finalHint,
			})
			finalHint = ""
			resp, stop, err = g.generateCheckedWithModel(ctx, g.modelWithoutTools(), synthHistory, budget, llmCalls)
		} else {
			resp, stop, err = g.generateChecked(ctx, history, budget, llmCalls)
		}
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
			stop := guardrailStopOutput(guardrails.KindMaxRetries, d)
			stop.guardrailReason = fmt.Sprintf("Maximum tool rounds reached (%d/%d)", d.Used, d.Limit)
			return stop, nil
		}

		out, newHistory, err := g.executeToolRound(ctx, resp, history)
		if err != nil {
			return nil, err
		}
		toolRounds++
		if out != nil && out.parked {
			early := []*schema.Message{}
			if len(newHistory) > len(history)+1 {
				early = newHistory[len(history)+1:]
			}
			return nil, &ToolParkedError{
				BaseHistory:  append([]*schema.Message(nil), history...),
				Assistant:    resp,
				EarlyResults: append([]*schema.Message(nil), early...),
			}
		}
		if out.CalledAgent != "" {
			out.ToolCalls = nil
			return out.SupervisorOutput, nil
		}
		if !out.toolExecuted {
			// Model asked for a tool outside the active set. If it exists in
			// the catalog, inject it and re-run the round (Tool RAG mid-run
			// recovery); otherwise nudge with available tool names instead of
			// silently surfacing prose that claims it will act.
			if expanded := g.expandAndRetryUnknownTool(ctx, resp, budget, llmCalls, toolRounds); expanded {
				continue
			}
			out.ToolCalls = nil
			history = append(history, &schema.Message{
				Role:    schema.User,
				Content: unknownToolNudge(g.config.Tools),
			})
			continue
		}
		if toolRoundWasEmpty(history, newHistory) {
			consecutiveEmptyRounds++
		} else {
			consecutiveEmptyRounds = 0
		}
		if toolRoundOnlySearch(history, newHistory) {
			consecutiveSearchOnlyRounds++
		} else {
			consecutiveSearchOnlyRounds = 0
		}
		history = newHistory
		if maxToolRounds > 0 && toolRounds >= maxToolRounds {
			finalHint = maxToolRoundsSynthesisHint
		} else if consecutiveEmptyRounds >= consecutiveEmptyToolRoundsLimit {
			finalHint = emptyLookupsSynthesisHint
		} else if consecutiveSearchOnlyRounds >= consecutiveSearchOnlyRoundsLimit {
			finalHint = repeatedSearchSynthesisHint
		}
		// Loop: next Generate consumes tool results (counts toward max_llm_calls).
	}
}

// modelWithoutTools disables tool calling on the final synthesis turn when the
// underlying model supports tool_choice="none".
func (g *SupervisorGraph) modelWithoutTools() model.ToolCallingChatModel {
	if b, ok := g.config.ChatModel.(*llmgateway.BifrostChatModel); ok {
		return b.WithToolChoice("none")
	}
	return g.config.ChatModel
}

// toolRoundWasEmpty reports whether every tool message appended in a round
// returned an empty / not-found lookup payload (ignoring error responses).
func toolRoundWasEmpty(before, after []*schema.Message) bool {
	checked := 0
	for i := len(before); i < len(after); i++ {
		m := after[i]
		if m == nil || m.Role != schema.Tool {
			continue
		}
		checked++
		if !isEmptyLookupResult(m.Content) {
			return false
		}
	}
	return checked > 0
}

// toolRoundOnlySearch reports whether the round executed tools and all of them were search_knowledge.
func toolRoundOnlySearch(before, after []*schema.Message) bool {
	checked := 0
	for i := len(before); i < len(after); i++ {
		m := after[i]
		if m == nil || m.Role != schema.Tool {
			continue
		}
		if m.Name != "search_knowledge" {
			return false
		}
		checked++
	}
	return checked > 0
}

func isEmptyLookupResult(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || s == "[]" || s == "{}" || s == "null" {
		return true
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(s), &obj); err == nil {
		if _, hasErr := obj["error"]; hasErr {
			return false
		}
		if found, ok := obj["found"].(bool); ok && !found {
			return true
		}
		if items, ok := obj["items"].([]any); ok && len(items) == 0 {
			return true
		}
		if chunks, ok := obj["chunks"].([]any); ok && len(chunks) == 0 {
			return true
		}
		if count, ok := obj["count"].(float64); ok && count == 0 {
			return true
		}
		return false
	}
	low := strings.ToLower(s)
	return strings.Contains(low, "no relevant") || strings.Contains(low, "no matching") || strings.Contains(low, "not found")
}

const emptyFirstTurnNudge = "Your previous reply was empty. Answer the user now. If arithmetic is needed, call the `add` tool. If posts are needed, call `fetch_post` (one or more times). Then give a short final answer."

const emptyAfterToolsNudge = "Using only the tool results above, answer the user briefly in plain language. Do not call tools again."

// expandAndRetryUnknownTool handles a tool call for a tool outside the active
// set: if the requested tools exist in the catalog (e.g. discovered earlier
// but not injected), it merges them into the active set and reports true so
// the caller re-runs the round. Returns false when nothing can be injected.
func (g *SupervisorGraph) expandAndRetryUnknownTool(ctx context.Context, resp *schema.Message, budget *guardrails.RunBudget, llmCalls, toolRounds int) bool {
	if g == nil || resp == nil || len(g.config.ToolCatalog) == 0 {
		return false
	}
	requested := make([]string, 0, len(resp.ToolCalls))
	for _, tc := range resp.ToolCalls {
		if n := strings.TrimSpace(tc.Function.Name); n != "" {
			requested = append(requested, n)
		}
	}
	if len(requested) == 0 {
		return false
	}
	missing := make([]string, 0, len(requested))
	active := map[string]struct{}{}
	for _, t := range g.config.Tools {
		active[t.Name] = struct{}{}
	}
	for _, n := range requested {
		if _, ok := active[n]; !ok {
			missing = append(missing, n)
		}
	}
	if len(missing) == 0 {
		return false
	}
	if d := guardrails.CheckMaxToolRounds(budget, toolRounds); !d.Allow {
		return false
	}
	added := ExpandTools(&g.config.Tools, g.config.ToolCatalog, missing, g.config.MaxActiveTools, len(missing))
	if added == 0 {
		return false
	}
	metrics.AddContextPolicyToolsExpanded(added)
	metrics.ObserveContextPolicyToolsInPrompt(len(g.config.Tools))
	bound, err := RebindChatModelTools(g.config.ChatModel, g.config.Tools)
	if err != nil {
		log.Printf("[agents/supervisor] rebind tools after unknown-call expand: %v", err)
		return false
	}
	if bound != nil {
		g.config.ChatModel = bound
	}
	log.Printf("[agents/supervisor] unknown tool call recovered: injected %d catalog tool(s) mid-run (%s)",
		added, strings.Join(missing, ", "))
	return true
}

// unknownToolNudge builds a user-role message listing the actually available
// tools so the model can answer instead of claiming it called a missing tool.
func unknownToolNudge(active []Tool) string {
	names := make([]string, 0, len(active))
	for _, t := range active {
		names = append(names, t.Name)
	}
	const maxList = 60
	if len(names) > maxList {
		names = append(names[:maxList], "…")
	}
	sort.Strings(names)
	return "The tool you tried to call is not available in this run. Available tools: " +
		strings.Join(names, ", ") + ". If the needed capability exists, call gm_discover_tools " +
		"with a query first — its schemas are injected mid-run — or answer the user with what you can."
}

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
	parked       bool
}

func (g *SupervisorGraph) executeToolRound(ctx context.Context, resp *schema.Message, baseHistory []*schema.Message) (*toolRoundResult, []*schema.Message, error) {
	g.emitRoundProgress(ctx, resp)
	output := &SupervisorOutput{
		Message:   resp,
		ToolCalls: resp.ToolCalls,
	}
	history := append(append([]*schema.Message(nil), baseHistory...), resp)
	toolExecuted := false
	parked := false

	for _, tc := range resp.ToolCalls {
		toolName := tc.Function.Name
		args := tc.Function.Arguments

		var registeredTool *Tool
		for i := range g.config.Tools {
			if g.config.Tools[i].Name == toolName {
				registeredTool = &g.config.Tools[i]
				break
			}
		}
		var parameters map[string]interface{}
		validateArgs := registeredTool != nil
		if registeredTool != nil {
			parameters = registeredTool.Parameters
		} else if _, ok := g.config.SubAgents[toolName]; ok {
			validateArgs = true
			parameters = map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{"type": "string"},
				},
			}
		}
		if validateArgs {
			args = NormalizeToolArguments(parameters, args)
			if err := ValidateToolArguments(parameters, args); err != nil {
				loopDetected := false
				if trace := RunTraceFromContext(ctx); trace != nil && len(args) <= maxToolArgumentsLen {
					threshold := guardrails.EffectiveDoomLoopThreshold(g.effectiveRunBudget())
					if blocked, _ := trace.CheckDoomLoop(toolName, args, threshold); blocked {
						guardrails.IncDoomLoopDetected()
						loopDetected = true
					}
				}
				feedback := invalidToolArgumentsFeedback(loopDetected, err.Error())
				toolCtx, toolSpan := observability.StartSpan(ctx, "tool."+toolName,
					attribute.String("langfuse.trace.name", "tool."+toolName),
					attribute.String("langsmith.trace.name", "tool."+toolName),
					attribute.String("langfuse.observation.type", "tool"),
					attribute.String("langsmith.span.kind", "tool"),
					attribute.String("gen_ai.tool.name", toolName),
				)
				toolSpan.RecordError(fmt.Errorf("invalid tool arguments"))
				argsHash := hashToolArguments(args)
				RecordToolExecution(toolCtx, ToolExecutionHit{
					Name:     toolName,
					ArgsHash: argsHash,
					Result:   feedback,
				})
				observability.AnnotateObservationIO(toolSpan, "sha256:"+argsHash, feedback)
				toolSpan.End()
				history = append(history, &schema.Message{
					Role:       schema.Tool,
					Content:    feedback,
					ToolCallID: tc.ID,
					Name:       toolName,
				})
				emitRunStep(ctx, "tool_invalid_args", "error", stepID("tool", tc.ID, toolName), toolName, "", feedback)
				if loopDetected {
					emitGuardrailStep(ctx, "", guardrails.KindDoomLoop, fmt.Sprintf("Tool %s was called repeatedly with identical invalid arguments", toolName))
				}
				toolExecuted = true
				continue
			}
		}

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
			delegateID := stepID("delegate", tc.ID, toolName)
			emitRunStep(ctx, "delegate_start", "running", delegateID, displayName, displayName, "")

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
				emitRunStep(ctx, "tool_error", "error", delegateID, displayName, displayName, err.Error())
				return nil, nil, fmt.Errorf("sub-agent %s (%s): %w", displayName, toolName, err)
			}
			if subResp != nil && strings.TrimSpace(subResp.Content) != "" {
				observability.AnnotateObservationIO(span, query, subResp.Content)
			}
			span.End()
			emitRunStep(ctx, "delegate_end", "done", delegateID, displayName, displayName, "")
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
			tier := t.RiskTier
			if tier == "" {
				tier = guardrails.ClassifyTool(toolName, "")
			}
			toolStepID := stepID("tool", tc.ID, toolName)
			emitRunStep(ctx, "tool_start", "running", toolStepID, toolName, "", "")
			if g.config.ApproveTool != nil {
				if err := g.config.ApproveTool(toolCtx, toolName, tier, args, tc.ID); err != nil {
					if errors.Is(err, ErrToolParked) {
						toolSpan.End()
						emitRunStep(ctx, "hitl_pending", "running", toolStepID, toolName, "", "waiting for approval")
						toolExecuted = true
						parked = true
						continue
					}
					emitRunStep(ctx, "tool_error", "error", toolStepID, toolName, "", err.Error())
					errContent := fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
					RecordToolExecution(toolCtx, ToolExecutionHit{
						Name:   toolName,
						Args:   args,
						Result: truncateForTelemetry(errContent, 500),
					})
					observability.AnnotateObservationIO(toolSpan, args, errContent)
					toolSpan.End()
					history = append(history, &schema.Message{
						Role:       schema.Tool,
						Content:    errContent,
						ToolCallID: tc.ID,
						Name:       toolName,
					})
					toolExecuted = true
					break
				}
			}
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
					emitGuardrailStep(ctx, toolStepID, guardrails.KindDoomLoop, fmt.Sprintf("Tool %s was called %d times in a row with identical arguments", toolName, threshold))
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
			toolCtx = WithSQLTraceSlot(toolCtx)
			toolStarted := time.Now()
			result, err := t.Run(toolCtx, json.RawMessage(args))
			if err != nil {
				emitRunStep(ctx, "tool_error", "error", toolStepID, toolName, "", err.Error())
				toolSpan.RecordError(err)
				errContent := fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
				RecordToolExecution(toolCtx, ToolExecutionHit{
					Name:      toolName,
					Args:      args,
					Result:    truncateForTelemetry(errContent, 500),
					LatencyMS: time.Since(toolStarted).Milliseconds(),
				})
				observability.AnnotateObservationIO(toolSpan, args, errContent)
				toolSpan.End()
				history = append(history, &schema.Message{
					Role:       schema.Tool,
					Content:    errContent,
					ToolCallID: tc.ID,
					Name:       toolName,
				})
				toolExecuted = true
				break
			}
			emitRunStep(ctx, "tool_end", "done", toolStepID, toolName, "", "")
			RecordToolExecution(toolCtx, ToolExecutionHit{
				Name:      toolName,
				Args:      args,
				Result:    truncateForTelemetry(result, 500),
				LatencyMS: time.Since(toolStarted).Milliseconds(),
			})
			observability.AnnotateObservationIO(toolSpan, args, result)
			toolSpan.End()
			if pol := g.config.ContextPolicy; pol != nil {
				if toolName == "sandbox_exec" {
					truncated := contextpolicy.TruncateSandboxExecResult(result, pol.MaxToolResultChars)
					if pol.MaxToolResultChars > 0 && len(truncated) < len(result) {
						metrics.AddContextPolicyTruncatedToolResult()
					}
					result = truncated
				} else {
					result = contextpolicy.TruncateToolResultWithMetric(result, pol.MaxToolResultChars, metrics.AddContextPolicyTruncatedToolResult)
				}
			}
			if IsDiscoverToolName(toolName) {
				result = g.applyDiscoverExpand(result)
			}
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

	if pol := g.config.ContextPolicy; pol != nil && pol.PruneToolResultsAfterRounds >= 0 {
		history = contextpolicy.PruneOldToolResultsWithMetric(history, pol.PruneToolResultsAfterRounds, metrics.AddContextPolicyPrunedToolRound)
	}

	return &toolRoundResult{SupervisorOutput: output, toolExecuted: toolExecuted, parked: parked}, history, nil
}
