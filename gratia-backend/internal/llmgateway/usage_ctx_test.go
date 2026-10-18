package llmgateway

import (
	"context"
	"testing"
)

// Tests for the per-request usage accumulator and its context plumbing.
// These cover the path that lets a single request aggregate token usage
// across multiple LLM calls (BifrostChatModel.Generate + streaming +
// agent tool sub-calls) so the dashboard / Roo Code display the real
// prompt/completion totals.
func TestWithUsageAccumulator(t *testing.T) {
	t.Run("attaches a fresh accumulator", func(t *testing.T) {
		ctx, acc := WithUsageAccumulator(context.Background())
		if acc == nil {
			t.Fatalf("expected non-nil accumulator")
		}
		if acc.PromptTokens != 0 || acc.CompletionTokens != 0 {
			t.Fatalf("expected zero values, got %+v", acc)
		}
		if got := UsageAccumulatorFromContext(ctx); got != acc {
			t.Fatalf("expected same accumulator instance from context")
		}
	})
	t.Run("returns nil when no accumulator attached", func(t *testing.T) {
		if got := UsageAccumulatorFromContext(context.Background()); got != nil {
			t.Fatalf("expected nil, got %+v", got)
		}
	})
	t.Run("multiple WithUsageAccumulator calls return different instances", func(t *testing.T) {
		ctx1, acc1 := WithUsageAccumulator(context.Background())
		ctx2, acc2 := WithUsageAccumulator(ctx1)
		if acc1 == acc2 {
			t.Fatalf("expected distinct accumulators")
		}
		if UsageAccumulatorFromContext(ctx2) != acc2 {
			t.Fatalf("expected ctx2 to expose acc2")
		}
	})
}

func TestRecordUsage(t *testing.T) {
	t.Run("nil-safe when no accumulator", func(t *testing.T) {
		// Should not panic when the context has no accumulator; the
		// implementation guards on the receiver.
		RecordUsage(context.Background(), 100, 50)
	})
	t.Run("sums tokens across multiple calls", func(t *testing.T) {
		ctx, acc := WithUsageAccumulator(context.Background())
		RecordUsage(ctx, 100, 50)
		RecordUsage(ctx, 25, 10)
		RecordUsage(ctx, 5, 0)
		if acc.PromptTokens != 130 {
			t.Fatalf("prompt=%d want 130", acc.PromptTokens)
		}
		if acc.CompletionTokens != 60 {
			t.Fatalf("completion=%d want 60", acc.CompletionTokens)
		}
	})
	t.Run("add on nil receiver is no-op", func(t *testing.T) {
		var acc *UsageAccumulator
		// Should not panic.
		acc.add(10, 20)
	})
}
