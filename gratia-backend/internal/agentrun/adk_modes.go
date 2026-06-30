package agentrun

import (
	"context"
	"fmt"
	"log"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/agents/memory"
	"gratia/internal/db"
	"gratia/internal/observability"
	"gratia/internal/retrieval"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

// runLeafADK executes a leaf agent via the Eino ADK ChatModelAgent +
// RAG middleware path. Equivalent to runLeaf (modes.go) when
// AGENT_RUNTIME_ADK=true is set.
func runLeafADK(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, opts Options, seedMsgs []*schema.Message) (Result, error) {
	ctx, span := observability.StartSpan(ctx, "LeafADK: "+agent.Name,
		attribute.String("langfuse.trace.name", "LeafADK: "+agent.Name),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("leaf.name", agent.Name),
		attribute.String("leaf.indicator", agent.Indicator),
	)
	defer span.End()

	chatModel := BuildChatModel(ctx, queries, agent)
	retriever, err := BuildRetriever(ctx, queries, agent)
	if err != nil {
		return Result{}, fmt.Errorf("leaf ADK: retriever: %w", err)
	}
	toolList, _ := BuildToolset(ctx, queries, agent, retriever, nil, opts.RunID)
	boundModel := bindTools(chatModel, toolList)

	store := opts.Store
	if seedMsgs != nil {
		store = memory.NewSliceMessageStore(seedMsgs)
	}
	history, err := store.GetMessages(ctx, opts.SessionID, agent.ChatMemoryLimit)
	if err != nil {
		return Result{}, fmt.Errorf("leaf ADK: load memory: %w", err)
	}

	sys := strings.TrimSpace(enrichSystemPromptWithGraph(ctx, queries, agent.SystemPrompt.String, agent))
	history = prependSystem(history, sys)

	var handlers []adk.ChatModelAgentMiddleware
	if retriever != nil {
		handlers = append(handlers, NewRAGMiddleware(retriever, agent.ID, agent.Name, agent.RagMode))
	}

	adkAgent, err := BuildLeafADK(ctx, LeafConfig{
		Name:        agent.Name,
		Description: buildAgentDescription(agent),
		Instruction: sys,
		ChatModel:   boundModel,
		Tools:       toolList,
		MaxIters:    leafMaxIters(agent),
		Handlers:    handlers,
		RetryConfig: defaultModelRetry(),
	})
	if err != nil {
		return Result{ChatModel: boundModel}, fmt.Errorf("leaf ADK: build: %w", err)
	}

	res, err := runADKAgent(ctx, adkAgent, history, opts)
	if err != nil {
		log.Printf("[agentrun/adk_leaf] agent=%s err=%v", agent.Name, err)
		return Result{ChatModel: boundModel}, err
	}
	res.ChatModel = boundModel
	res.AgentIndicator = agent.Indicator
	return res, nil
}

// runSupervisorADK executes a routing agent via BuildRouterADK. Each child
// is built as its own leaf (with RAG + memory), wrapped as a tool via
// subAgentAsTool.
func runSupervisorADK(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, opts Options, childIDs []uuid.UUID) (Result, error) {
	ctx, supSpan := observability.StartSpan(ctx, "RouterADK: "+agent.Name,
		attribute.String("langfuse.trace.name", "RouterADK: "+agent.Name),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("router.name", agent.Name),
		attribute.String("router.indicator", agent.Indicator),
	)
	defer supSpan.End()

	chatModel := BuildChatModel(ctx, queries, agent)
	retriever, err := BuildRetriever(ctx, queries, agent)
	if err != nil {
		return Result{}, fmt.Errorf("router ADK: retriever: %w", err)
	}
	// BuildToolset discovers the SubAgents (call_agent_* delegate tools).
	// We pass only the delegate tools to bindTools so the BifrostChatModel
	// advertises them; the router ADK then wraps each child as an
	// AgentTool whose name MUST match the delegate tool name.
	toolList, subAgents := BuildToolset(ctx, queries, agent, retriever, childIDs, opts.RunID)
	delegateTools := filterDelegateTools(toolList)
	boundModel := bindTools(chatModel, delegateTools)
	// Router delegates on the first turn ("auto") and then summarizes
	// the child's response into prose. Forcing tool_choice="required"
	// caused an infinite delegation loop on every model we tested
	// (openrouter/{gemini,deepseek} re-emitted a tool_call after the
	// sub-agent returned). The strong directive prompt + auto works
	// for both gemini and deepseek in practice; see E3 router smoke
	// test notes in docs/EINO_RESEARCH_AND_PLAN.md.

	sys := enrichSystemPromptWithGraph(ctx, queries, agent.SystemPrompt.String, agent)
	delegateSys := buildSupervisorSystemPrompt(sys, delegateTools)
	history, err := opts.Store.GetMessages(ctx, opts.SessionID, agent.ChatMemoryLimit)
	if err != nil {
		return Result{}, fmt.Errorf("router ADK: load memory: %w", err)
	}
	history = prependSystem(history, delegateSys)

	children := make([]ChildConfig, 0, len(subAgents))
	for _, childID := range childIDs {
		child, err := queries.GetAgentByID(ctx, childID)
		if err != nil || !child.Enabled {
			continue
		}
		leafAgent, err := runLeafADKAgentBuilder(ctx, queries, child, opts.RunID)
		if err != nil {
			log.Printf("[agentrun/router_adk] child %s: build failed: %v", child.Indicator, err)
			continue
		}
		children = append(children, ChildConfig{Sub: leafAgent})
	}

	if len(children) == 0 {
		return Result{}, fmt.Errorf("router ADK: no runnable children for %s", agent.Indicator)
	}

	router, err := BuildRouterADK(ctx, RouterConfig{
		Name:        agent.Name,
		Description: buildAgentDescription(agent),
		Instruction: delegateSys,
		ChatModel:   boundModel,
		Children:    children,
		MaxIters:    5,
		RetryConfig: defaultModelRetry(),
	})
	if err != nil {
		return Result{ChatModel: boundModel}, fmt.Errorf("router ADK: build: %w", err)
	}

	// Router: no streaming until upstream tool_call fragment re-assembly is stable.
	res, err := runADKAgent(ctx, router, history, Options{})
	if err != nil {
		return Result{ChatModel: boundModel}, err
	}
	res.ChatModel = boundModel
	res.AgentIndicator = agent.Indicator
	return res, nil
}

// runLeafADKAgentBuilder builds a leaf ChatModelAgent for use as a router
// child. Reuses runLeafADK's logic but returns the agent itself.
//
// IMPORTANT: the leaf's Name must match the legacy "call_agent_<slug>"
// naming so the Bifrost tool_call (resolved by BifrostChatModel's tools
// list) matches the AgentTool's name in the ADK toolsNode.
func runLeafADKAgentBuilder(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, runID uuid.UUID) (adk.Agent, error) {
	chatModel := BuildChatModel(ctx, queries, agent)
	retriever, err := BuildRetriever(ctx, queries, agent)
	if err != nil {
		return nil, err
	}
	toolList, _ := BuildToolset(ctx, queries, agent, retriever, nil, runID)
	boundModel := bindTools(chatModel, toolList)

	var handlers []adk.ChatModelAgentMiddleware
	if retriever != nil {
		handlers = append(handlers, NewRAGMiddleware(retriever, agent.ID, agent.Name, agent.RagMode))
	}

	return BuildLeafADK(ctx, LeafConfig{
		Name:        SubAgentToolName(agent.Name, agent.Indicator),
		Description: buildAgentDescription(agent),
		Instruction: strings.TrimSpace(enrichSystemPromptWithGraph(ctx, queries, agent.SystemPrompt.String, agent)),
		ChatModel:   boundModel,
		Tools:       toolList,
		MaxIters:    leafMaxIters(agent),
		Handlers:    handlers,
		RetryConfig: defaultModelRetry(),
	})
}

func prependSystem(history []*schema.Message, sys string) []*schema.Message {
	if sys == "" {
		return history
	}
	out := make([]*schema.Message, 0, len(history)+1)
	out = append(out, &schema.Message{Role: schema.System, Content: sys})
	return append(out, history...)
}

func buildAgentDescription(agent db.GratiaAgent) string {
	if agent.Description.Valid {
		if s := strings.TrimSpace(agent.Description.String); s != "" {
			return s
		}
	}
	return agent.Name
}

func leafMaxIters(agent db.GratiaAgent) int {
	return 10
}

// filterDelegateTools keeps only the call_agent_* delegate tools and
// drops search_knowledge / graph_* tools. The router has no RAG pipeline
// of its own (RAG lives on the children via NewRAGMiddleware).
func filterDelegateTools(tools []agents.Tool) []agents.Tool {
	out := make([]agents.Tool, 0, len(tools))
	for _, t := range tools {
		if _, ok := agents.SubAgentIndicatorFromToolName(t.Name); ok {
			out = append(out, t)
		}
	}
	return out
}

var (
	_ = retrieval.EinoHybridRetriever{}
	_ = agents.TypeLeaf
)
