package agentmemory

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
)

type writeBudgetKey struct{}

// writeBudgetTracker counts memory write tool calls per memory ID within one agent run.
type writeBudgetTracker struct {
	mu    sync.Mutex
	used  map[uuid.UUID]int
	limit map[uuid.UUID]int
}

// WithWriteBudget attaches a per-run write budget tracker (call once per agent Run).
func WithWriteBudget(ctx context.Context) context.Context {
	if _, ok := ctx.Value(writeBudgetKey{}).(*writeBudgetTracker); ok {
		return ctx
	}
	return context.WithValue(ctx, writeBudgetKey{}, &writeBudgetTracker{
		used:  map[uuid.UUID]int{},
		limit: map[uuid.UUID]int{},
	})
}

func registerWriteBudget(ctx context.Context, memoryID uuid.UUID, budget int) {
	if budget < 0 {
		budget = 0
	}
	t, ok := ctx.Value(writeBudgetKey{}).(*writeBudgetTracker)
	if !ok || t == nil {
		return
	}
	t.mu.Lock()
	if _, seen := t.limit[memoryID]; !seen {
		t.limit[memoryID] = budget
	}
	t.mu.Unlock()
}

func isMemoryWriteTool(baseName string) bool {
	return baseName == "memory_write_page" || baseName == "memory_message_send"
}

func consumeWriteBudget(ctx context.Context, memoryID uuid.UUID, slug string, budget int) error {
	t, ok := ctx.Value(writeBudgetKey{}).(*writeBudgetTracker)
	if !ok || t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, seen := t.limit[memoryID]; !seen {
		t.limit[memoryID] = budget
	}
	limit := t.limit[memoryID]
	if limit == 0 {
		return fmt.Errorf("shared memory %q: write budget per run is 0 (memory_write_page / memory_message_send blocked)", slug)
	}
	if t.used[memoryID] >= limit {
		return fmt.Errorf("shared memory %q: write budget exhausted (%d writes per run)", slug, limit)
	}
	t.used[memoryID]++
	return nil
}
