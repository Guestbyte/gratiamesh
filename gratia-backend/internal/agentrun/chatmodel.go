// Package agentrun builds and executes the supervisor graph for one
// agent-invocation request. It is the bridge between the HTTP layer in
// internal/handlers/ (which only does transport) and the agent runtime
// in internal/agents/ (which is provider-agnostic and cannot import db).
//
// It lives OUTSIDE internal/agents/ on purpose: the boundary test in
// internal/agents/boundary_test.go forbids the agents subtree from
// touching internal/db. The wiring that mixes db + agent runtime
// therefore belongs at this level.
//
// Files in this package each own one piece of the wiring:
//   - chatmodel.go: pick the LLM and instantiate a BifrostChatModel.
//   - retriever.go: build the hybrid retriever from the agent's knowledge.
//   - tools.go:     gather built-in tools and discover sibling sub-agents.
//   - runner.go:    orchestrate the above and call SupervisorGraph.Invoke.
//
// Nothing in this package writes HTTP responses; that is left to the
// handler so streaming and content negotiation stay in one place.
package agentrun

import (
	"context"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
)

// BuildChatModel resolves the LLM linked to the given agent and returns
// a Bifrost-backed eino ChatModel ready to call. Returns nil when:
//   - the agent has no LLM linked, OR
//   - the LLM row is disabled, OR
//   - Bifrost cannot produce a non-empty model id (provider/model mismatch).
//
// Callers must handle nil explicitly (the supervisor accepts a nil model
// and falls back to a "no-llm" answer).
func BuildChatModel(ctx context.Context, queries *db.Queries, agent db.GratiaAgent) *llmgateway.BifrostChatModel {
	return BuildChatModelWithReasoning(ctx, queries, agent, nil)
}

// BuildChatModelWithReasoning builds the configured chat model, allowing a
// request-provided reasoning object to override the agent/LLM defaults.
func BuildChatModelWithReasoning(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, requested *llmgateway.ChatReasoning) *llmgateway.BifrostChatModel {
	if !agent.LLMID.Valid {
		return nil
	}
	llm, err := queries.GetLLMByID(ctx, agent.LLMID.UUID)
	if err != nil || !llm.Enabled {
		return nil
	}
	gateway := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase())
	mid := llmgateway.BifrostModelID(llm.Provider, llmgateway.EffectiveModelName(llm.ModelName, llm.Name))
	if mid == "" {
		return nil
	}
	m := llmgateway.NewBifrostChatModel(gateway, mid).
		WithTemperature(llmgateway.EffectiveTemperature(agent.Temperature, llm.Temperature))
	if reasoning := llmgateway.ResolveChatReasoning(agent.ReasoningEffort, llm.ReasoningEffort, requested); reasoning != nil {
		m = m.WithReasoningConfig(*reasoning)
	}
	return m
}
