package handlers

import (
	"context"
	"encoding/json"
	"fmt"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

type linkedMCPToolConfig struct {
	MCPServerName string                 `json:"mcp_server_name"`
	MCPToolName   string                 `json:"mcp_tool_name"`
	InputSchema   map[string]interface{} `json:"input_schema"`
	TimeoutMS     int                    `json:"timeout_ms"`
}

func resolveSandboxMCPServerName(ctx context.Context, q *db.Queries, sandbox db.GratiaSandbox) string {
	if sandbox.MCPServerID.Valid {
		if srv, err := q.GetMCPServerByID(ctx, sandbox.MCPServerID.UUID); err == nil && srv.Name != "" {
			return srv.Name
		}
	}
	return sandbox.Name
}

func mcpToolConfigMatches(cfg linkedMCPToolConfig, serverName, commandName string) bool {
	toolName := cfg.MCPToolName
	if toolName == "" {
		return false
	}
	return cfg.MCPServerName == serverName && toolName == commandName
}

func parseLinkedMCPToolConfig(raw []byte) (linkedMCPToolConfig, error) {
	cfg := linkedMCPToolConfig{}
	if len(raw) == 0 {
		return cfg, fmt.Errorf("empty tool config")
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("decode mcp tool config: %w", err)
	}
	return cfg, nil
}

func mergeMCPToolConfigFromCommand(existing []byte, inputSchema []byte, description string, timeoutSec int32) ([]byte, error) {
	cfg, err := parseLinkedMCPToolConfig(existing)
	if err != nil {
		return nil, err
	}
	if len(inputSchema) > 0 {
		var schema map[string]interface{}
		if err := json.Unmarshal(inputSchema, &schema); err != nil {
			return nil, fmt.Errorf("decode input_schema: %w", err)
		}
		cfg.InputSchema = schema
	}
	if timeoutSec > 0 {
		cfg.TimeoutMS = int(timeoutSec) * 1000
	}
	return json.Marshal(cfg)
}

func syncMCPToolsForSandboxCommand(ctx context.Context, q *db.Queries, sandbox db.GratiaSandbox, cmd db.GratiaSandboxCommand) (int, error) {
	serverName := resolveSandboxMCPServerName(ctx, q, sandbox)
	tools, err := q.ListTools(ctx)
	if err != nil {
		return 0, fmt.Errorf("list tools: %w", err)
	}
	desc := ""
	if cmd.Description.Valid {
		desc = cmd.Description.String
	}
	synced := 0
	for _, tool := range tools {
		if tool.ToolType != "mcp" {
			continue
		}
		cfg, err := parseLinkedMCPToolConfig(tool.Config)
		if err != nil || !mcpToolConfigMatches(cfg, serverName, cmd.Name) {
			continue
		}
		newCfg, err := mergeMCPToolConfigFromCommand(tool.Config, cmd.InputSchema, desc, cmd.ExecutionTimeoutSec)
		if err != nil {
			return synced, err
		}
		_, err = q.UpdateTool(ctx, db.UpdateToolParams{
			ID:          tool.ID,
			Name:        tool.Name,
			ToolType:    tool.ToolType,
			Description: pgtype.Text{String: desc, Valid: desc != ""},
			Config:      newCfg,
			Enabled:     tool.Enabled,
		})
		if err != nil {
			return synced, fmt.Errorf("update tool %s: %w", tool.Name, err)
		}
		synced++
	}
	return synced, nil
}
