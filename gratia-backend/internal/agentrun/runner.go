package agentrun

import (
	"context"

	"gratia/internal/agentmemory"
	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/agents/memory"
	"gratia/internal/db"
	"gratia/internal/hitlgate"
	"gratia/internal/llmgateway"
	"gratia/internal/runstep"
	"gratia/internal/sqlaccess"

	"github.com/cloudwego/eino/schema"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

// Options carries everything the runner needs that is not already part of
// the agent row itself. The handler is responsible for resolving the
// session, persisting the user message, and providing a usable store.
type Options struct {
	SessionID uuid.UUID
	RunID     uuid.UUID
	Store     memory.Store
	// Reasoning, when non-nil, is the reasoning object supplied by the chat
	// client and overrides the agent/LLM configured default.
	Reasoning *llmgateway.ChatReasoning
	// Stream asks the runner to deliver intermediate chunks (assistant
	// text deltas) when the underlying agent supports streaming.
	// Emit, when non-nil, is called for every chunk the runner produces.
	Stream bool
	Emit   func(*schema.Message)
	// EmitStep, when non-nil, receives localized execution-step events.
	// StepLocale is en or es (language of the user message).
	EmitStep   func(runstep.Step)
	StepLocale string
	// ExtraUserKnowledgeIDs are user-owned knowledge collection IDs to
	// merge into the root agent's retriever scope (Mis Documentos / Q1.4).
	// They are NEVER taken from the client: the handler resolves them from
	// the authenticated user's owner_user_id. Only applied at the root
	// agent — not propagated to subagents.
	ExtraUserKnowledgeIDs []uuid.UUID
}

// Run executes one synchronous agent invocation based on orchestration mode
// via SupervisorGraph (leaf, supervisor, chain).
func Run(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, opts Options) (result Result, runErr error) {
	llmgateway.CaptureRun(ctx, opts.RunID, agent)
	ctx = llmgateway.WithPoolRunAffinity(ctx)
	ctx, trace := agents.WithRunTrace(ctx)
	ctx = agentmemory.WithWriteBudget(ctx)
	var steps []runstep.Step
	pol, _ := contextpolicy.Parse(agent.ContextPolicy)
	progressEnabled := pol != nil && pol.ProgressEnabled()
	if (agent.ShowExecutionSteps || progressEnabled) && opts.EmitStep != nil {
		ctx = runstep.Bind(ctx, opts.StepLocale, func(s runstep.Step) {
			if !agent.ShowExecutionSteps && s.Kind != runstep.KindProgress {
				return
			}
			steps = append(steps, s)
			opts.EmitStep(s)
		})
	} else if agent.ShowExecutionSteps && opts.EmitStep == nil {
		// Non-streaming runs still persist and return their execution steps.
		ctx = runstep.Bind(ctx, opts.StepLocale, func(s runstep.Step) {
			steps = append(steps, s)
		})
	}
	defer func() {
		result.KnowledgeHits = trace.KnowledgeHitsCopy()
		result.KnowledgeIDs = trace.KnowledgeIDsCopy()
		result.Citations = trace.CitationsCopy()
		result.ToolExecutions = trace.ToolExecutionsCopy()
		result.ExecutionSteps = runstep.Compact(steps)
		if runErr == nil {
			attachLiteralQuotes(ctx, queries, agent, &result)
		}
	}()
	ctx = withToolScope(ctx, agent, opts)
	if err := hitlgate.CheckPII(ctx, queries, agent); err != nil {
		return Result{AgentIndicator: agent.Indicator}, err
	}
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

// withToolScope is shared by Run and by approved tools executed on HITL resume.
func withToolScope(ctx context.Context, agent db.GratiaAgent, opts Options) context.Context {
	scope := agents.ToolInvocationScope{
		AgentID:   agent.ID,
		RunID:     opts.RunID,
		SessionID: opts.SessionID,
	}
	if reqID := middleware.GetReqID(ctx); reqID != "" {
		scope.RequestID = reqID
	}
	ctx = agents.WithToolInvocationScope(ctx, scope)
	ctx = sqlaccess.WithTurnCounter(ctx)
	return ctx
}
