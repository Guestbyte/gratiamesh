package agents

import (
	"context"
	"fmt"

	"gratia/internal/guardrails"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
)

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
