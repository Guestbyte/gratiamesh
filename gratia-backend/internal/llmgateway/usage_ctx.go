package llmgateway

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

type usageAccumulatorKey struct{}

// UsageAccumulator sums token usage across multiple LLM calls in one request
// and remembers the latest Model Pool resolution for FinOps and run traces.
type UsageAccumulator struct {
	mu               sync.Mutex
	PromptTokens     int32
	CompletionTokens int32

	captured   bool
	runID      uuid.UUID
	agentID    uuid.UUID
	costCenter string
	routeTrace        *PoolRouteTrace
	lastProvider      string
	lastModelSent     string
	lastModelResponse string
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
	a.mu.Lock()
	a.PromptTokens += prompt
	a.CompletionTokens += completion
	a.mu.Unlock()
}

// RecordUsage adds token counts from one upstream completion to ctx.
func RecordUsage(ctx context.Context, prompt, completion int32) {
	UsageAccumulatorFromContext(ctx).add(prompt, completion)
}

// RecordPoolResolution stores the latest pool routing trace on ctx so
// RecordUsageLog attributes cost to the real resolved llm_id and attaches
// routing details to usage_log.metadata.
func RecordPoolResolution(ctx context.Context, trace PoolRouteTrace) {
	acc := UsageAccumulatorFromContext(ctx)
	if acc == nil {
		return
	}
	cp := trace
	if len(trace.Attempts) > 0 {
		cp.Attempts = append([]PoolAttemptTrace(nil), trace.Attempts...)
	}
	if trace.Selector != nil {
		selCopy := *trace.Selector
		cp.Selector = &selCopy
	}
	acc.mu.Lock()
	acc.routeTrace = &cp
	acc.mu.Unlock()
}

// LastPoolResolution returns a copy of the latest pool route trace on ctx, or nil.
func LastPoolResolution(ctx context.Context) *PoolRouteTrace {
	acc := UsageAccumulatorFromContext(ctx)
	if acc == nil {
		return nil
	}
	acc.mu.Lock()
	defer acc.mu.Unlock()
	if acc.routeTrace == nil {
		return nil
	}
	cp := *acc.routeTrace
	if len(acc.routeTrace.Attempts) > 0 {
		cp.Attempts = append([]PoolAttemptTrace(nil), acc.routeTrace.Attempts...)
	}
	if acc.routeTrace.Selector != nil {
		selCopy := *acc.routeTrace.Selector
		cp.Selector = &selCopy
	}
	return &cp
}

// RecordUpstreamResolution remembers the exact provider and model from the latest upstream LLM call.
func RecordUpstreamResolution(ctx context.Context, provider, modelSent, modelResponse string) {
	acc := UsageAccumulatorFromContext(ctx)
	if acc == nil {
		return
	}
	acc.mu.Lock()
	if provider != "" {
		acc.lastProvider = provider
	}
	if modelSent != "" {
		acc.lastModelSent = modelSent
	}
	if modelResponse != "" {
		acc.lastModelResponse = modelResponse
	}
	acc.mu.Unlock()
}

// LastUpstream returns the latest recorded (provider, modelSent, modelResponse).
func (a *UsageAccumulator) LastUpstream() (string, string, string) {
	if a == nil {
		return "", "", ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastProvider, a.lastModelSent, a.lastModelResponse
}
