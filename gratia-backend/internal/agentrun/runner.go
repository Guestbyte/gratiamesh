package agentrun

import (
	"context"

	"gratia/internal/agents"
	"gratia/internal/agents/memory"
	"gratia/internal/db"

	"github.com/google/uuid"
)

// Options carries everything the runner needs that is not already part of
// the agent row itself. The handler is responsible for resolving the
// session, persisting the user message, and providing a usable store.
type Options struct {
	SessionID uuid.UUID
	RunID     uuid.UUID
	Store     memory.Store
}

// Run executes one synchronous agent invocation based on orchestration mode.
func Run(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, opts Options) (Result, error) {
	mode := agents.NormalizeAgentType(agent.AgentType)
	cfg := agents.ParseOrchestrationConfig(agent.OrchestrationConfig)

	switch mode {
	case agents.TypeExternal:
		return Result{AgentIndicator: agent.Indicator}, ErrExternalAgent
	case agents.TypeChain:
		return runChain(ctx, queries, agent, opts, cfg.Steps)
	case agents.TypeSupervisor:
		return runSupervisor(ctx, queries, agent, opts, cfg.Children)
	default:
		return runLeaf(ctx, queries, agent, opts, nil)
	}
}
