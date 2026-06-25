package agentrun

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
)

// ChildConfig describes one sub-agent available to a router. The router
// decides (via its model) which sub-agent tool to call; the sub-agent
// itself runs to completion and returns control to the router.
type ChildConfig struct {
	// Sub is the sub-agent ChatModelAgent. Its Name is used as the tool
	// name when wrapped via subAgentAsTool.
	Sub adk.Agent
}

// RouterConfig holds the parameters needed to build a router
// ChatModelAgent whose tools are sub-agents. The router's job is purely
// "decide which sub-agent handles this request"; it does not own a RAG
// pipeline of its own (RAG is attached to each leaf via middleware).
type RouterConfig struct {
	Name        string
	Description string
	Instruction string
	ChatModel   model.ToolCallingChatModel
	Children    []ChildConfig
	MaxIters    int
	// RetryConfig defaults to defaultModelRetry() when nil.
	RetryConfig *adk.ModelRetryConfig
}

// BuildRouterADK constructs a router ChatModelAgent that exposes the
// configured sub-agents as tools (via adk.NewAgentTool). The router
// uses ReAct (MaxIterations) to decide which sub-agent to call.
//
// This is the GratiaMesh replacement for adk/prebuilt/supervisor, which
// the upstream maintainers marked NOT RECOMMENDED in Eino v0.9.9.
func BuildRouterADK(ctx context.Context, cfg RouterConfig) (adk.Agent, error) {
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		return nil, fmt.Errorf("agentrun: router name is required")
	}
	desc := strings.TrimSpace(cfg.Description)
	if desc == "" {
		desc = name
	}
	if cfg.ChatModel == nil {
		return nil, fmt.Errorf("agentrun: router %q has nil ChatModel", name)
	}
	if len(cfg.Children) == 0 {
		return nil, fmt.Errorf("agentrun: router %q has no children", name)
	}

	delegateTools := make([]tool.BaseTool, 0, len(cfg.Children))
	for i, child := range cfg.Children {
		if child.Sub == nil {
			return nil, fmt.Errorf("agentrun: router %q child[%d] is nil", name, i)
		}
		bt, err := subAgentAsTool(ctx, child.Sub)
		if err != nil {
			return nil, fmt.Errorf("agentrun: router %q child[%d] (%s): %w", name, i, child.Sub.Name(ctx), err)
		}
		delegateTools = append(delegateTools, bt)
	}

	maxIters := cfg.MaxIters
	if maxIters <= 0 {
		maxIters = 5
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
			ToolsNodeConfig: compose.ToolsNodeConfig{Tools: delegateTools},
		},
		Handlers:         nil,
		ModelRetryConfig: retry,
	})
}
