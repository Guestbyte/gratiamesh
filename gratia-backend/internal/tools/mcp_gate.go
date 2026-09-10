package tools

import (
	"encoding/json"
	"fmt"
	"strings"
)

// MCPServerGateConfig is the admin gate stored in mcp_servers.config.
//
// Semantics:
//   - key omitted / null / [] → ungated (compat + empty UI field)
//   - ["a","b"] → only those remote tool names (mcp_tool_name) may be created / loaded / invoked
type MCPServerGateConfig struct {
	AllowedTools *[]string `json:"allowed_tools"`
}

// ParseMCPServerGate reads allowed_tools from mcp_servers.config JSON.
func ParseMCPServerGate(configJSON []byte) MCPServerGateConfig {
	var g MCPServerGateConfig
	if len(configJSON) == 0 {
		return g
	}
	_ = json.Unmarshal(configJSON, &g)
	return g
}

// MCPToolAllowed reports whether mcpToolName may be used for this server gate.
func MCPToolAllowed(configJSON []byte, mcpToolName string) bool {
	g := ParseMCPServerGate(configJSON)
	if g.AllowedTools == nil || len(*g.AllowedTools) == 0 {
		return true
	}
	name := strings.TrimSpace(mcpToolName)
	for _, a := range *g.AllowedTools {
		if strings.TrimSpace(a) == name {
			return true
		}
	}
	return false
}

// ErrMCPToolGated is returned when the admin gate blocks a tool name.
func ErrMCPToolGated(serverName, toolName string) error {
	return fmt.Errorf("mcp server %q admin gate denies tool %q", serverName, toolName)
}
