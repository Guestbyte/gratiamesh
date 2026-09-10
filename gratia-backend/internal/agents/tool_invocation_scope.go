package agents

import (
	"context"

	"github.com/google/uuid"
)

type toolInvocationScopeKey struct{}

// ToolInvocationScope carries run context for tool audit (Phase 1 MCP).
type ToolInvocationScope struct {
	RequestID string
	AgentID   uuid.UUID
	RunID     uuid.UUID
	SessionID uuid.UUID
	ToolID    uuid.UUID
	ToolName  string
}

// WithToolInvocationScope attaches audit scope for downstream tool adapters.
func WithToolInvocationScope(ctx context.Context, scope ToolInvocationScope) context.Context {
	return context.WithValue(ctx, toolInvocationScopeKey{}, scope)
}

// ToolInvocationScopeFromContext returns scope when set by agentrun.
func ToolInvocationScopeFromContext(ctx context.Context) (ToolInvocationScope, bool) {
	scope, ok := ctx.Value(toolInvocationScopeKey{}).(ToolInvocationScope)
	return scope, ok
}

// WithToolInvocationTool enriches scope with the logical tool row about to run.
func WithToolInvocationTool(ctx context.Context, toolID uuid.UUID, toolName string) context.Context {
	scope, ok := ToolInvocationScopeFromContext(ctx)
	if !ok {
		scope = ToolInvocationScope{}
	}
	scope.ToolID = toolID
	scope.ToolName = toolName
	return WithToolInvocationScope(ctx, scope)
}
