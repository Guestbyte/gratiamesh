package agents

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/guardrails"
	"gratia/internal/observability"

	"github.com/cloudwego/eino/schema"
	"go.opentelemetry.io/otel/attribute"
)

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

// handleToolCalls executes one tool batch and, when local tools ran, one follow-up
// Generate (supervisor routing path). Leaf ReAct uses executeToolRound + invokeLeaf loop.
func (g *SupervisorGraph) handleToolCalls(ctx context.Context, resp *schema.Message, baseHistory []*schema.Message, budget *guardrails.RunBudget, llmCalls, toolRounds int) (*SupervisorOutput, error) {
	if len(resp.ToolCalls) == 0 {
		return &SupervisorOutput{Message: resp}, nil
	}
	if d := guardrails.CheckMaxToolRounds(budget, toolRounds); !d.Allow {
		stop := guardrailStopOutput(guardrails.KindMaxRetries, d)
		stop.guardrailReason = fmt.Sprintf("Maximum tool rounds reached (%d/%d)", d.Used, d.Limit)
		return stop, nil
	}
	round, history, err := g.executeToolRound(ctx, resp, baseHistory)
	if err != nil {
		return nil, err
	}
	if round != nil && round.parked {
		early := []*schema.Message{}
		if len(history) > len(baseHistory)+1 {
			early = history[len(baseHistory)+1:]
		}
		return nil, &ToolParkedError{
			BaseHistory:  append([]*schema.Message(nil), baseHistory...),
			Assistant:    resp,
			EarlyResults: append([]*schema.Message(nil), early...),
		}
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
