package agentrun

import (
	"context"
	"errors"

	"gratia/internal/agents"
	"gratia/internal/agents/memory"
	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// Options carries everything the runner needs that is not already part of
// the agent row itself. The handler is responsible for resolving the
// session, persisting the user message, and providing a usable store.
type Options struct {
	SessionID uuid.UUID
	Store     *memory.PostgresMessageStore
}

// Result captures the outcome of one Run call so the handler can write
// the response without needing to know about supervisor internals.
type Result struct {
	AgentIndicator string
	Message        *schema.Message
	ToolCalls      []schema.ToolCall
	CalledAgent    string
	// ChatModel exposes the model that was bound to the agent (after
	// WithTools), so a streaming caller can decide whether SSE is even
	// possible (nil ⇒ "no llm" fallback).
	ChatModel *llmgateway.BifrostChatModel
}

// ErrBuildToolModel is returned when the chat model exists but the
// runtime fails to bind the tool descriptors. Distinct from "no model"
// so the handler can surface a clearer 502.
var ErrBuildToolModel = errors.New("failed to bind tools to chat model")

// Run executes one synchronous agent invocation: it resolves the chat
// model, retriever, tools and sub-agents, builds the supervisor graph
// and returns its output without touching HTTP.
//
// The caller is expected to:
//  1. persist the user message in the store BEFORE calling Run,
//  2. append result.Message to the store AFTER a successful run.
//
// Splitting persistence is intentional: it lets the streaming handler
// flush the assistant message to the wire before paying for the DB write.
func Run(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, opts Options) (Result, error) {
	chatModel := BuildChatModel(ctx, queries, agent)

	retriever, err := BuildRetriever(ctx, queries, agent)
	if err != nil {
		return Result{}, err
	}

	toolList, subAgents := BuildToolset(ctx, queries, agent.ID, retriever)

	modelWithTools := bindTools(chatModel, toolList)

	supervisor := agents.NewSupervisorGraph(agents.SupervisorConfig{
		AgentID:      agent.ID,
		SystemPrompt: agent.SystemPrompt.String,
		Tools:        toolList,
		SubAgents:    subAgents,
		MessageStore: opts.Store,
		Retriever:    retriever,
		ChatModel:    modelWithTools,
	})

	output, err := supervisor.Invoke(ctx, agents.SupervisorInput{
		SessionID: opts.SessionID,
		UserQuery: "",
	})
	if err != nil {
		return Result{ChatModel: modelWithTools}, err
	}

	return Result{
		AgentIndicator: agent.Indicator,
		Message:        output.Message,
		ToolCalls:      output.ToolCalls,
		CalledAgent:    output.CalledAgent,
		ChatModel:      modelWithTools,
	}, nil
}

// bindTools wires the tool schemas onto a chat model. Returns the
// original model if there's nothing to bind or if the runtime refuses
// the binding — falling back to the no-tool path is safer than failing
// the whole run for a tool-metadata error.
func bindTools(chatModel *llmgateway.BifrostChatModel, toolList []agents.Tool) *llmgateway.BifrostChatModel {
	if chatModel == nil || len(toolList) == 0 {
		return chatModel
	}
	toolInfos := make([]*schema.ToolInfo, 0, len(toolList))
	for _, t := range toolList {
		toolInfos = append(toolInfos, &schema.ToolInfo{
			Name: t.Name,
			Desc: t.Description,
		})
	}
	bound, err := chatModel.WithTools(toolInfos)
	if err != nil {
		return chatModel
	}
	if m, ok := bound.(*llmgateway.BifrostChatModel); ok {
		return m
	}
	return chatModel
}
