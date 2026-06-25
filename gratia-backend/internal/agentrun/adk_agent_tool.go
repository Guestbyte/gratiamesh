package agentrun

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/agents"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/tool"
)

// subAgentAsTool wraps a sub-agent ChatModelAgent as a tool.BaseTool, so the
// router ChatModelAgent can invoke it via a tool call. This is the
// replacement for the adk/prebuilt/supervisor package (NOT RECOMMENDED
// upstream) and matches the agent_tool.NewAgentTool pattern recommended by
// CloudWeGo for Eino v0.9.x.
//
// The agent's Name becomes the tool name. Callers should pre-set the
// agent's Name to the desired tool name (e.g. "call_agent_<slug>") so the
// Bifrost tool_call (resolved by the BifrostChatModel's tools list)
// matches the AgentTool's name in the ADK toolsNode.
func subAgentAsTool(ctx context.Context, sub adk.Agent) (tool.BaseTool, error) {
	if sub == nil {
		return nil, fmt.Errorf("agentrun: nil sub-agent")
	}
	if name := sub.Name(ctx); strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("agentrun: sub-agent has empty Name (required by adk.NewAgentTool)")
	}
	if desc := sub.Description(ctx); strings.TrimSpace(desc) == "" {
		return nil, fmt.Errorf("agentrun: sub-agent %q has empty Description (required by adk.NewAgentTool)", sub.Name(ctx))
	}
	return adk.NewAgentTool(ctx, sub), nil
}

// SubAgentToolName returns the tool name used for delegating to a
// sub-agent. It mirrors agents.CallAgentToolNameForAgent so the
// downstream handlers (which call SubAgentIndicatorFromToolName to
// recover the indicator) keep working unchanged.
func SubAgentToolName(displayName, indicator string) string {
	return agents.CallAgentToolNameForAgent(displayName, indicator)
}
