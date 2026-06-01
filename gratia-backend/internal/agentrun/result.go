package agentrun

import (
	"errors"

	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
)

// Result captures the outcome of one Run call so the handler can write
// the response without needing to know about supervisor internals.
type Result struct {
	AgentIndicator string
	Message        *schema.Message
	ToolCalls      []schema.ToolCall
	CalledAgent     string
	CalledAgentName string
	ChatModel       *llmgateway.BifrostChatModel
}

// ErrBuildToolModel is returned when the chat model exists but the
// runtime fails to bind the tool descriptors.
var ErrBuildToolModel = errors.New("failed to bind tools to chat model")
