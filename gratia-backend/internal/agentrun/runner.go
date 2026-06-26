package agentrun

import (
	"context"
	"os"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/agents/memory"
	"gratia/internal/db"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// Options carries everything the runner needs that is not already part of
// the agent row itself. The handler is responsible for resolving the
// session, persisting the user message, and providing a usable store.
type Options struct {
	SessionID uuid.UUID
	RunID     uuid.UUID
	Store     memory.Store
	// Stream asks the runner to deliver intermediate chunks (assistant
	// text deltas) when the underlying agent supports streaming
	// (currently: the Eino ADK runtime). Emit, when non-nil, is called
	// for every chunk the runner produces. The legacy (non-ADK)
	// runtime ignores Stream/Emit.
	Stream bool
	Emit   func(*schema.Message)
}

// adkRuntimeEnabled reports whether the ADK-backed agent runner should be
// used. Default is false (legacy SupervisorGraph). Opt in with
// AGENT_RUNTIME_ADK=true.
var adkRuntimeEnabled = strings.EqualFold(strings.TrimSpace(os.Getenv("AGENT_RUNTIME_ADK")), "true")

// ForceADKRuntimeForTest flips the runtime flag in-process. Returns a
// restore function so tests can defer it.
func ForceADKRuntimeForTest(enabled bool) func() {
	prev := adkRuntimeEnabled
	adkRuntimeEnabled = enabled
	return func() { adkRuntimeEnabled = prev }
}

// Run executes one synchronous agent invocation based on orchestration mode.
//
// When AGENT_RUNTIME_ADK=true (process env) the leaf and supervisor modes
// dispatch to the Eino ADK ChatModelAgent + AgentTool path (runLeafADK /
// runSupervisorADK). When false (default), the legacy SupervisorGraph
// implementation in modes.go is used. The chain and external branches
// remain unchanged for now.
func Run(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, opts Options) (Result, error) {
	mode := agents.NormalizeAgentType(agent.AgentType)
	cfg := agents.ParseOrchestrationConfig(agent.OrchestrationConfig)

	switch mode {
	case agents.TypeExternal:
		return Result{AgentIndicator: agent.Indicator}, ErrExternalAgent
	case agents.TypeChain:
		return runChain(ctx, queries, agent, opts, cfg.Steps)
	case agents.TypeSupervisor:
		if adkRuntimeEnabled {
			return runSupervisorADK(ctx, queries, agent, opts, cfg.Children)
		}
		return runSupervisor(ctx, queries, agent, opts, cfg.Children)
	default:
		if adkRuntimeEnabled {
			return runLeafADK(ctx, queries, agent, opts, nil)
		}
		return runLeaf(ctx, queries, agent, opts, nil)
	}
}
