package agentrun

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/agents"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
)

// LeafConfig holds the parameters needed to build a leaf ChatModelAgent.
// A leaf is a single-agent ADK unit with its own model, tools, system
// prompt, and (optionally) middleware hooks. Leaves can be exposed to
// a router as tools via subAgentAsTool.
type LeafConfig struct {
	Name         string
	Description  string
	Instruction  string
	ChatModel    model.ToolCallingChatModel
	Tools        []agents.Tool
	MaxIters     int
	Handlers     []adk.ChatModelAgentMiddleware
	RetryConfig  *adk.ModelRetryConfig
}

// BuildLeafADK returns a runnable ChatModelAgent. It is the building
// block for both top-level leaf agents and the sub-agents exposed to a
// router as tools.
func BuildLeafADK(ctx context.Context, cfg LeafConfig) (adk.Agent, error) {
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		return nil, fmt.Errorf("agentrun: leaf agent name is required")
	}
	desc := strings.TrimSpace(cfg.Description)
	if desc == "" {
		desc = name
	}
	if cfg.ChatModel == nil {
		return nil, fmt.Errorf("agentrun: leaf %q has nil ChatModel", name)
	}
	tools, err := gratiaToolsToEino(cfg.Tools)
	if err != nil {
		return nil, fmt.Errorf("agentrun: leaf %q tools: %w", name, err)
	}
	maxIters := cfg.MaxIters
	if maxIters <= 0 {
		maxIters = 10
	}
	retry := cfg.RetryConfig
	if retry == nil {
		retry = defaultModelRetry()
	}
	return adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:          name,
		Description:   desc,
		Instruction:   cfg.Instruction,
		Model:         cfg.ChatModel,
		MaxIterations: maxIters,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools},
		},
		Handlers:         cfg.Handlers,
		ModelRetryConfig: retry,
	})
}
