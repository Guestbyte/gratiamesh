package llmgateway

import (
	"context"

	"github.com/google/uuid"
)

type usageAccumulatorKey struct{}

// UsageAccumulator sums token usage across multiple LLM calls in one request.
type UsageAccumulator struct {
	PromptTokens     int32
	CompletionTokens int32

	captured   bool
	runID      uuid.UUID
	agentID    uuid.UUID
	costCenter string
}

// WithUsageAccumulator attaches a per-request usage accumulator to ctx.
func WithUsageAccumulator(ctx context.Context) (context.Context, *UsageAccumulator) {
	acc := &UsageAccumulator{}
	return context.WithValue(ctx, usageAccumulatorKey{}, acc), acc
}

// UsageAccumulatorFromContext returns the accumulator, or nil.
func UsageAccumulatorFromContext(ctx context.Context) *UsageAccumulator {
	acc, _ := ctx.Value(usageAccumulatorKey{}).(*UsageAccumulator)
	return acc
}

func (a *UsageAccumulator) add(prompt, completion int32) {
	if a == nil {
		return
	}
	a.PromptTokens += prompt
	a.CompletionTokens += completion
}

// RecordUsage adds token counts from one upstream completion to ctx.
func RecordUsage(ctx context.Context, prompt, completion int32) {
	UsageAccumulatorFromContext(ctx).add(prompt, completion)
}
