package agentrun

import (
	"errors"

	"gratia/internal/agents"
	"gratia/internal/guardrails"
	"gratia/internal/llmgateway"
	"gratia/internal/runstep"

	"github.com/cloudwego/eino/schema"
)

// Result captures the outcome of one Run call so the handler can write
// the response without needing to know about supervisor internals.
type Result struct {
	AgentIndicator  string
	Message         *schema.Message
	ToolCalls       []schema.ToolCall
	CalledAgent     string
	CalledAgentName string
	KnowledgeIDs    []string
	KnowledgeHits   []agents.KnowledgeHit
	Citations       []agents.CitationHit
	QuoteClaims     []guardrails.QuoteClaim
	ToolExecutions  []agents.ToolExecutionHit
	ExecutionSteps  []runstep.Step
	GuardrailKind   string
	ToolRounds      int
	SchemaOK        *bool
	SchemaError     string
	ChatModel       *llmgateway.BifrostChatModel
	// Streamed is true when the runner emitted chunks via Emit during
	// execution. The SSE handler uses this to avoid duplicating the
	// final content as a separate frame.
	Streamed bool
}

// ErrBuildToolModel is returned when the chat model exists but the
// runtime fails to bind the tool descriptors.
var ErrBuildToolModel = errors.New("failed to bind tools to chat model")

// ErrEmptyCompletion is returned when the upstream LLM produces no
// assistant content and no tool calls (e.g. context too long, content
// filter, streaming truncation). The HTTP handler converts this into a
// 200 with a user-facing fallback message so tool-driven callers do
// not loop on a 502.
var ErrEmptyCompletion = errors.New("agent produced empty completion")

// ErrLLMUpstream is returned for transient upstream LLM failures (502/503/504
// from Bifrost). Like ErrEmptyCompletion, it is mapped to a 200 with a
// fallback by the HTTP handler.
var ErrLLMUpstream = errors.New("LLM upstream failure")
