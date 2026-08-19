package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"gratia/internal/agents"
	"gratia/internal/db"
)

type MCPToolConfig struct {
	MCPServerName string                 `json:"mcp_server_name"`
	MCPToolName   string                 `json:"mcp_tool_name"`
	InputSchema   map[string]interface{} `json:"input_schema"`
	TimeoutMS     int                    `json:"timeout_ms"`
}

type mcpJSONRPCRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      string      `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

type mcpJSONRPCResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *mcpRPCError    `json:"error"`
}

type mcpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpCallResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

var mcpInitCache sync.Map

func MCPTool(ctx context.Context, queries *db.Queries, row db.GratiaTool) (agents.Tool, error) {
	cfg, err := parseMCPToolConfig(row.Config)
	if err != nil {
		return agents.Tool{}, err
	}
	if cfg.MCPServerName == "" {
		return agents.Tool{}, fmt.Errorf("tool %s: missing mcp_server_name", row.Name)
	}
	if cfg.MCPToolName == "" {
		cfg.MCPToolName = row.Name
	}
	description := strings.TrimSpace(row.Description.String)
	if description == "" {
		description = "Call external MCP tool " + cfg.MCPToolName
	}

	return agents.Tool{
		Name:        row.Name,
		Description: description,
		Parameters:  cfg.InputSchema,
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			ctx = agents.WithToolExecMeta(ctx, agents.ToolExecMeta{
				Backend:    "mcp",
				ToolType:   row.ToolType,
				MCPServer:  cfg.MCPServerName,
				MCPCommand: cfg.MCPToolName,
			})
			return callMCPTool(ctx, queries, cfg, args)
		},
	}, nil
}

func parseMCPToolConfig(raw []byte) (MCPToolConfig, error) {
	cfg := MCPToolConfig{}
	if len(raw) == 0 {
		return cfg, fmt.Errorf("empty config")
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("decode mcp config: %w", err)
	}
	if cfg.TimeoutMS <= 0 {
		cfg.TimeoutMS = 5000
	}
	return cfg, nil
}

func callMCPTool(ctx context.Context, queries *db.Queries, cfg MCPToolConfig, args json.RawMessage) (string, error) {
	server, err := queries.GetMCPServerByName(ctx, cfg.MCPServerName)
	if err != nil {
		return "", fmt.Errorf("resolve mcp server %q: %w", cfg.MCPServerName, err)
	}
	if !server.Enabled {
		return "", fmt.Errorf("mcp server %q is disabled", cfg.MCPServerName)
	}

	timeout := time.Duration(cfg.TimeoutMS) * time.Millisecond
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := initializeMCP(callCtx, server.Name, server.URL); err != nil {
		return "", err
	}

	var decodedArgs map[string]interface{}
	if len(args) > 0 {
		if err := json.Unmarshal(args, &decodedArgs); err != nil {
			return "", fmt.Errorf("decode tool args: %w", err)
		}
	}
	if decodedArgs == nil {
		decodedArgs = map[string]interface{}{}
	}

	log.Printf("[tools/mcp] call server=%q tool=%q args=%s", cfg.MCPServerName, cfg.MCPToolName, truncateLogJSON(args, 300))

	var result mcpCallResult
	if err := doMCPRequest(callCtx, server.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "tools-call",
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      cfg.MCPToolName,
			"arguments": decodedArgs,
		},
	}, &result); err != nil {
		return "", err
	}

	if result.IsError {
		if len(result.Content) > 0 && strings.TrimSpace(result.Content[0].Text) != "" {
			return "", fmt.Errorf("mcp tool %s: %s", cfg.MCPToolName, result.Content[0].Text)
		}
		return "", fmt.Errorf("mcp tool %s failed", cfg.MCPToolName)
	}

	for _, item := range result.Content {
		if item.Type == "text" && strings.TrimSpace(item.Text) != "" {
			log.Printf("[tools/mcp] ok server=%q tool=%q result=%s", cfg.MCPServerName, cfg.MCPToolName, truncateLogJSON([]byte(item.Text), 300))
			return item.Text, nil
		}
	}
	return "{}", nil
}

func truncateLogJSON(raw []byte, max int) string {
	s := strings.TrimSpace(string(raw))
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func initializeMCP(ctx context.Context, serverName, serverURL string) error {
	cacheKey := serverName + "|" + serverURL
	if _, ok := mcpInitCache.Load(cacheKey); ok {
		return nil
	}
	if err := doMCPRequest(ctx, serverURL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "initialize",
		Method:  "initialize",
		Params: map[string]interface{}{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]interface{}{},
			"clientInfo": map[string]interface{}{
				"name":    "gratiamesh",
				"version": "dev",
			},
		},
	}, nil); err != nil {
		return fmt.Errorf("initialize mcp server %q: %w", serverName, err)
	}
	mcpInitCache.Store(cacheKey, struct{}{})
	return nil
}

func doMCPRequest(ctx context.Context, serverURL string, payload mcpJSONRPCRequest, out interface{}) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal mcp request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(serverURL, "/"), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build mcp request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("post mcp request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("mcp http status %d", resp.StatusCode)
	}

	var rpcResp mcpJSONRPCResponse
	if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return fmt.Errorf("decode mcp response: %w", err)
	}
	if rpcResp.Error != nil {
		return fmt.Errorf("mcp rpc error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	if out == nil || len(rpcResp.Result) == 0 {
		return nil
	}
	if err := json.Unmarshal(rpcResp.Result, out); err != nil {
		return fmt.Errorf("decode mcp result: %w", err)
	}
	return nil
}
