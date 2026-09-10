package handlers

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMcpToolConfigMatches(t *testing.T) {
	cfg := linkedMCPToolConfig{MCPServerName: "poc-python", MCPToolName: "add"}
	require.True(t, mcpToolConfigMatches(cfg, "poc-python", "add"))
	require.False(t, mcpToolConfigMatches(cfg, "poc-python", "fetch_post"))
	require.False(t, mcpToolConfigMatches(cfg, "murcia-tourism", "add"))
}

func TestMergeMCPToolConfigFromCommand(t *testing.T) {
	existing, err := json.Marshal(linkedMCPToolConfig{
		MCPServerName: "poc-python",
		MCPToolName:   "add",
		InputSchema:   map[string]interface{}{"type": "object"},
		TimeoutMS:     60000,
	})
	require.NoError(t, err)
	schema := []byte(`{"type":"object","properties":{"a":{"type":"number"}}}`)
	out, err := mergeMCPToolConfigFromCommand(existing, schema, "Sum numbers", 45)
	require.NoError(t, err)
	var merged linkedMCPToolConfig
	require.NoError(t, json.Unmarshal(out, &merged))
	require.Equal(t, "poc-python", merged.MCPServerName)
	require.Equal(t, 45000, merged.TimeoutMS)
	require.NotNil(t, merged.InputSchema["properties"])
}
