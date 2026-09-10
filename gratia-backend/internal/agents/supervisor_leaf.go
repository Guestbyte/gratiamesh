package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/guardrails"
	"gratia/internal/metrics"
	"gratia/internal/observability"

	"github.com/cloudwego/eino/schema"
	"go.opentelemetry.io/otel/attribute"
)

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
			RecordToolExecution(toolCtx, ToolExecutionHit{
				Name:   toolName,
				Args:   args,
				Result: truncateForTelemetry(result, 500),
			})
			observability.AnnotateObservationIO(toolSpan, args, result)
			toolSpan.End()
			if pol := g.config.ContextPolicy; pol != nil {
				result = contextpolicy.TruncateToolResultWithMetric(result, pol.MaxToolResultChars, metrics.AddContextPolicyTruncatedToolResult)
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

	return &toolRoundResult{SupervisorOutput: output, toolExecuted: toolExecuted}, history, nil
}
