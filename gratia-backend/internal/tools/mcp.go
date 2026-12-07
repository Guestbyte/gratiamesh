package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"gratia/internal/agents"
	"gratia/internal/alerts"
	"gratia/internal/cryptoenvelope"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// HeaderMCPKey is the shared API↔MCP auth header (snapshot fetch + invoke).
// It is only attached for platform-operated runners; see mcp_auth.go.
const HeaderMCPKey = "X-Gratia-MCP-Key"

const (
	defaultMCPToolTimeoutMS = 60000
	mcpClientTimeoutGraceMS = 5000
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

type mcpHTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

const mcpMaxResponseBytes = 4 << 20

var (
	mcpInitCache    sync.Map
	mcpSessionCache sync.Map
	mcpHTTPClient   mcpHTTPDoer = newMCPHTTPClient()
)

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
	if queries != nil {
		server, err := queries.GetMCPServerByName(ctx, cfg.MCPServerName)
		if err != nil {
			return agents.Tool{}, fmt.Errorf("resolve mcp server %q: %w", cfg.MCPServerName, err)
		}
		if !MCPToolAllowed(server.Config, cfg.MCPToolName) {
			return agents.Tool{}, ErrMCPToolGated(server.Name, cfg.MCPToolName)
		}
	}
	description := strings.TrimSpace(row.Description.String)
	if description == "" {
		description = "Call external MCP tool " + cfg.MCPToolName
	}

	toolID := row.ID
	toolName := row.Name
	toolType := row.ToolType

	return agents.Tool{
		Name:        row.Name,
		Description: description,
		Parameters:  cfg.InputSchema,
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			ctx = agents.WithToolExecMeta(ctx, agents.ToolExecMeta{
				Backend:    "mcp",
				ToolType:   toolType,
				MCPServer:  cfg.MCPServerName,
				MCPCommand: cfg.MCPToolName,
			})
			ctx = agents.WithToolInvocationTool(ctx, toolID, toolName)
			// Full JSON Schema at every entry (agent, HITL resume, sandbox, HTTP invoke); empty schema keeps legacy behaviour.
			if len(cfg.InputSchema) > 0 {
				if verr := agents.ValidateToolArguments(cfg.InputSchema, string(args)); verr != nil {
					return "", fmt.Errorf("invalid tool arguments: %w", verr)
				}
			}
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
		cfg.TimeoutMS = defaultMCPToolTimeoutMS
	}
	return cfg, nil
}

// InvokeMCPToolAtURL calls tools/call on an MCP server URL (admin test / direct invoke).
// The platform key is attached only when serverURL is a platform runner
// (shouldSendPlatformKey with no server config).
func InvokeMCPToolAtURL(ctx context.Context, serverURL, toolName string, args json.RawMessage, timeoutMS int) (string, error) {
	return InvokeMCPToolAtURLWithConfig(ctx, serverURL, toolName, args, timeoutMS, nil)
}

func InvokeMCPToolAtURLWithConfig(ctx context.Context, serverURL, toolName string, args json.RawMessage, timeoutMS int, serverConfig []byte) (string, error) {
	if timeoutMS <= 0 {
		timeoutMS = defaultMCPToolTimeoutMS
	}
	callCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMS+mcpClientTimeoutGraceMS)*time.Millisecond)
	defer cancel()

	sendKey := shouldSendPlatformKey(serverURL, serverConfig)
	if !sendKey {
		logPlatformKeyWithheld(mcpLogTarget(serverURL), serverURL, serverConfig)
	}
	if err := initializeMCP(callCtx, mcpLogTarget(serverURL), serverURL, serverConfig, sendKey); err != nil {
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

	var mcpResult mcpCallResult
	if err := doMCPRequest(callCtx, serverURL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "admin-test",
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      toolName,
			"arguments": decodedArgs,
		},
	}, &mcpResult, serverConfig, sendKey); err != nil {
		return "", err
	}
	if mcpResult.IsError {
		if len(mcpResult.Content) > 0 && strings.TrimSpace(mcpResult.Content[0].Text) != "" {
			return "", fmt.Errorf("mcp tool %s: %s", toolName, mcpResult.Content[0].Text)
		}
		return "", fmt.Errorf("mcp tool %s failed", toolName)
	}
	for _, item := range mcpResult.Content {
		if item.Type == "text" && strings.TrimSpace(item.Text) != "" {
			return item.Text, nil
		}
	}
	return "{}", nil
}

func callMCPTool(ctx context.Context, queries *db.Queries, cfg MCPToolConfig, args json.RawMessage) (result string, err error) {
	start := time.Now()
	scope, _ := agents.ToolInvocationScopeFromContext(ctx)
	argsHash := hashToolArgs(args)
	var resultOut string

	defer func() {
		recordToolInvocation(ctx, queries, scope, cfg, args, argsHash, resultOut, time.Since(start), err)
	}()

	server, err := queries.GetMCPServerByName(ctx, cfg.MCPServerName)
	if err != nil {
		return "", fmt.Errorf("resolve mcp server %q: %w", cfg.MCPServerName, err)
	}
	if !server.Enabled {
		return "", fmt.Errorf("mcp server %q is disabled", cfg.MCPServerName)
	}
	if !MCPToolAllowed(server.Config, cfg.MCPToolName) {
		return "", ErrMCPToolGated(server.Name, cfg.MCPToolName)
	}

	timeout := time.Duration(cfg.TimeoutMS+mcpClientTimeoutGraceMS) * time.Millisecond
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sendKey := shouldSendPlatformKey(server.URL, server.Config)
	if !sendKey {
		logPlatformKeyWithheld(server.Name, server.URL, server.Config)
	}
	if sendKey {
		if sb, sbErr := queries.GetSandboxByMCPServerID(callCtx, uuid.NullUUID{UUID: server.ID, Valid: true}); sbErr == nil {
			if plain, perr := sandboxPlainRuntimeKey(sb); perr == nil && plain != "" {
				callCtx = WithMCPInvokeKey(callCtx, plain)
			}
		}
	}
	if err := initializeMCP(callCtx, server.Name, server.URL, server.Config, sendKey); err != nil {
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

	logMCPEvent("call", scope, cfg, argsHash, 0, true, "")

	var mcpResult mcpCallResult
	if err := doMCPRequest(callCtx, server.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "tools-call",
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      cfg.MCPToolName,
			"arguments": decodedArgs,
		},
	}, &mcpResult, server.Config, sendKey); err != nil {
		return "", err
	}

	if mcpResult.IsError {
		if len(mcpResult.Content) > 0 && strings.TrimSpace(mcpResult.Content[0].Text) != "" {
			resultOut = mcpResult.Content[0].Text
			return "", fmt.Errorf("mcp tool %s: %s", cfg.MCPToolName, mcpResult.Content[0].Text)
		}
		return "", fmt.Errorf("mcp tool %s failed", cfg.MCPToolName)
	}

	for _, item := range mcpResult.Content {
		if item.Type == "text" && strings.TrimSpace(item.Text) != "" {
			resultOut = item.Text
			return resultOut, nil
		}
	}
	resultOut = "{}"
	return resultOut, nil
}

func hashToolArgs(args json.RawMessage) string {
	if len(args) == 0 {
		return ""
	}
	sum := sha256.Sum256(args)
	return hex.EncodeToString(sum[:])
}

func logMCPEvent(event string, scope agents.ToolInvocationScope, cfg MCPToolConfig, argsHash string, latencyMs int64, ok bool, errMsg string) {
	log.Printf(
		"[tools/mcp] event=%s request_id=%q agent_id=%s run_id=%s tool=%q mcp_server=%q mcp_tool=%q args_hash=%s latency_ms=%d ok=%t err=%q",
		event,
		scope.RequestID,
		uuidOrDash(scope.AgentID),
		uuidOrDash(scope.RunID),
		firstNonEmpty(scope.ToolName, cfg.MCPToolName),
		cfg.MCPServerName,
		cfg.MCPToolName,
		truncateLogJSON([]byte(argsHash), 16),
		latencyMs,
		ok,
		truncateLogJSON([]byte(errMsg), 120),
	)
}

func uuidOrDash(id uuid.UUID) string {
	if id == uuid.Nil {
		return "-"
	}
	return id.String()
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return "-"
}

func recordToolInvocation(ctx context.Context, queries *db.Queries, scope agents.ToolInvocationScope, cfg MCPToolConfig, args json.RawMessage, argsHash, resultText string, latency time.Duration, callErr error) {
	latencyMs := int32(latency.Milliseconds())
	ok := callErr == nil
	errCode := pgtype.Text{}
	errMsg := pgtype.Text{}
	if callErr != nil {
		errCode = pgtype.Text{String: classifyMCPError(callErr), Valid: true}
		errMsg = pgtype.Text{String: truncateLogJSON([]byte(callErr.Error()), 500), Valid: true}
	}

	logMCPEvent("done", scope, cfg, argsHash, int64(latencyMs), ok, errMsg.String)

	if queries == nil {
		return
	}

	toolName := scope.ToolName
	if toolName == "" {
		toolName = cfg.MCPToolName
	}

	argsJSON := []byte(nil)
	if trimmed := truncateLogJSON(args, 8192); trimmed != "" {
		argsJSON = []byte(trimmed)
	}
	resultStored := pgtype.Text{}
	if trimmed := truncateLogJSON([]byte(resultText), 16384); trimmed != "" {
		resultStored = pgtype.Text{String: trimmed, Valid: true}
	}

	params := db.InsertToolInvocationParams{
		RequestID:    pgtype.Text{String: scope.RequestID, Valid: scope.RequestID != ""},
		AgentID:      nullUUID(scope.AgentID),
		RunID:        nullUUID(scope.RunID),
		SessionID:    nullUUID(scope.SessionID),
		ToolID:       nullUUID(scope.ToolID),
		ToolName:     toolName,
		ToolType:     "mcp",
		MCPServer:    pgtype.Text{String: cfg.MCPServerName, Valid: cfg.MCPServerName != ""},
		MCPTool:      pgtype.Text{String: cfg.MCPToolName, Valid: cfg.MCPToolName != ""},
		ArgsHash:     pgtype.Text{String: argsHash, Valid: argsHash != ""},
		ArgsJSON:     argsJSON,
		ResultText:   resultStored,
		LatencyMs:    latencyMs,
		Ok:           ok,
		ErrorCode:    errCode,
		ErrorMessage: errMsg,
	}

	if _, err := queries.InsertToolInvocation(ctx, params); err != nil {
		log.Printf("[tools/mcp] event=audit_fail tool=%q err=%v", toolName, err)
	}
	if callErr != nil {
		alerts.MaybeMCPInvokeError(ctx, queries, cfg.MCPServerName, toolName, errCode.String)
	}
}

func nullUUID(id uuid.UUID) uuid.NullUUID {
	if id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: id, Valid: true}
}

func classifyMCPError(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "execution exceeded"), strings.Contains(msg, "execution_timeout"):
		return "execution_timeout"
	case strings.Contains(msg, "context deadline exceeded"), strings.Contains(msg, "timeout"):
		return "timeout"
	case strings.Contains(msg, "mcp http status"):
		return "http_error"
	case strings.Contains(msg, "mcp rpc error"):
		return "rpc_error"
	case strings.Contains(msg, "is disabled"):
		return "server_disabled"
	case strings.Contains(msg, "mcp tool"):
		return "tool_error"
	default:
		return "error"
	}
}

func truncateLogJSON(raw []byte, max int) string {
	s := strings.TrimSpace(string(raw))
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func initializeMCP(ctx context.Context, serverName, serverURL string, serverConfig []byte, sendPlatformKey bool) error {
	auth := parseMCPServerAuth(serverConfig)
	cacheKey := mcpInitCacheKey(serverName, serverURL, auth, sendPlatformKey)
	if _, ok := mcpInitCache.Load(cacheKey); ok {
		return nil
	}
	if err := doMCPRequest(ctx, serverURL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "initialize",
		Method:  "initialize",
		Params: map[string]interface{}{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    map[string]interface{}{},
			"clientInfo": map[string]interface{}{
				"name":    "gratiamesh",
				"version": "dev",
			},
		},
	}, nil, serverConfig, sendPlatformKey); err != nil {
		return fmt.Errorf("initialize mcp server %q: %w", serverName, err)
	}
	_ = doMCPRequest(ctx, serverURL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
	}, nil, serverConfig, sendPlatformKey)
	mcpInitCache.Store(cacheKey, struct{}{})
	return nil
}

type mcpInvokeKeyContextKey struct{}

// WithMCPInvokeKey overrides X-Gratia-MCP-Key for one call chain (per-sandbox sb_*).
func WithMCPInvokeKey(ctx context.Context, key string) context.Context {
	key = strings.TrimSpace(key)
	if key == "" {
		return ctx
	}
	return context.WithValue(ctx, mcpInvokeKeyContextKey{}, key)
}

func mcpInvokeKeyFromContext(ctx context.Context) string {
	s, _ := ctx.Value(mcpInvokeKeyContextKey{}).(string)
	return strings.TrimSpace(s)
}

// resolveMCPInvokeKey returns the key the API sends on POST /mcp.
// Prefer per-sandbox sb_* from context; else GRATIA_MCP_PUBLISH_KEY.
func resolveMCPInvokeKey() (string, error) {
	return resolveMCPInvokeKeyCtx(context.Background())
}

func resolveMCPInvokeKeyCtx(ctx context.Context) (string, error) {
	if key := mcpInvokeKeyFromContext(ctx); key != "" {
		return key, nil
	}
	key := strings.TrimSpace(os.Getenv("GRATIA_MCP_PUBLISH_KEY"))
	if key != "" {
		return key, nil
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("GRATIA_MCP_ALLOW_INSECURE_PUBLISH_KEY")), "true") {
		return "dev-mcp-key", nil
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))) {
	case "development", "dev", "local", "test":
		return "dev-mcp-key", nil
	default:
		return "", fmt.Errorf("GRATIA_MCP_PUBLISH_KEY is required")
	}
}

// doMCPRequest POSTs one JSON-RPC message. sendPlatformKey must come from
// shouldSendPlatformKey; when false the platform secret is neither resolved nor
// sent, so external servers also work on installs without GRATIA_MCP_PUBLISH_KEY.
func doMCPRequest(ctx context.Context, serverURL string, payload mcpJSONRPCRequest, out interface{}, serverConfig []byte, sendPlatformKey bool) error {
	auth := parseMCPServerAuth(serverConfig)
	serverName := mcpLogTarget(serverURL)
	cacheKey := mcpInitCacheKey(serverName, serverURL, auth, sendPlatformKey)
	sessionID := getMCPSession(cacheKey)

	resp, err := postMCPMessage(ctx, mcpHTTPClient, serverURL, payload, auth, sendPlatformKey, sessionID)
	if err != nil {
		return fmt.Errorf("post mcp request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound && sessionID != "" {
		clearMCPSession(cacheKey)
		mcpInitCache.Delete(cacheKey)
		if initErr := initializeMCP(ctx, serverName, serverURL, serverConfig, sendPlatformKey); initErr != nil {
			return initErr
		}
		sessionID = getMCPSession(cacheKey)
		resp, err = postMCPMessage(ctx, mcpHTTPClient, serverURL, payload, auth, sendPlatformKey, sessionID)
		if err != nil {
			return fmt.Errorf("post mcp request: %w", err)
		}
		defer resp.Body.Close()
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return fmt.Errorf("mcp http status %d (redirects are not followed; register the final MCP URL)", resp.StatusCode)
		}
		return fmt.Errorf("mcp http status %d", resp.StatusCode)
	}

	if sid := strings.TrimSpace(resp.Header.Get(headerMCPSessionID)); sid != "" {
		setMCPSession(cacheKey, sid)
	}

	wantID := strings.TrimSpace(payload.ID)
	respBody, err := readMCPResponseBody(resp, wantID)
	if err != nil {
		return err
	}
	if len(respBody) == 0 {
		return nil
	}
	return decodeMCPRPCPayload(respBody, wantID, out)
}

func sandboxPlainRuntimeKey(sandbox db.GratiaSandbox) (string, error) {
	if len(sandbox.RuntimeKeyEnc) == 0 {
		return "", fmt.Errorf("no runtime key")
	}
	return cryptoenvelope.Decrypt(sandbox.RuntimeKeyEnc)
}
