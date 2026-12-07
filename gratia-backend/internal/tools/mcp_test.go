package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gratia/internal/agents"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestDoMCPRequest_InitializeAndToolsCall(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "test-mcp-key")
	mcpInitCache = sync.Map{}
	t.Cleanup(func() { mcpInitCache = sync.Map{} })

	var gotMethods []string
	var gotKeys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKeys = append(gotKeys, r.Header.Get(HeaderMCPKey))
		var req mcpJSONRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		gotMethods = append(gotMethods, req.Method)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"initialize","result":{}}`))
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/call":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"tools-call","result":{"content":[{"type":"text","text":"{\"ok\":true,\"data\":{\"sum\":8}}"}],"isError":false}}`))
		default:
			t.Fatalf("unexpected method %q", req.Method)
		}
	}))
	defer srv.Close()

	mcpHTTPClient = srv.Client()
	t.Cleanup(func() { mcpHTTPClient = newMCPHTTPClient() })

	ctx := context.Background()
	if err := initializeMCP(ctx, "test", srv.URL, nil, true); err != nil {
		t.Fatalf("initialize: %v", err)
	}

	var result mcpCallResult
	if err := doMCPRequest(ctx, srv.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "tools-call",
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "add",
			"arguments": map[string]interface{}{"a": 3, "b": 5},
		},
	}, &result, nil, true); err != nil {
		t.Fatalf("tools/call: %v", err)
	}
	if result.IsError || len(result.Content) == 0 {
		t.Fatalf("result=%+v", result)
	}
	if !strings.Contains(result.Content[0].Text, `"sum":8`) {
		t.Fatalf("text=%q", result.Content[0].Text)
	}
	if len(gotMethods) < 2 || gotMethods[0] != "initialize" || gotMethods[len(gotMethods)-1] != "tools/call" {
		t.Fatalf("methods=%v", gotMethods)
	}
	for i, k := range gotKeys {
		if k != "test-mcp-key" {
			t.Fatalf("request %d missing MCP key header: %q", i, k)
		}
	}
}

func TestDoMCPRequest_RPCError(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"1","error":{"code":-32601,"message":"unknown tool"}}`))
	}))
	defer srv.Close()

	mcpHTTPClient = srv.Client()
	t.Cleanup(func() { mcpHTTPClient = newMCPHTTPClient() })

	err := doMCPRequest(context.Background(), srv.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "1",
		Method:  "tools/call",
	}, nil, nil, true)
	if err == nil || !strings.Contains(err.Error(), "mcp rpc error") {
		t.Fatalf("err=%v", err)
	}
}

func TestDoMCPRequest_HTTPError(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	mcpHTTPClient = srv.Client()
	t.Cleanup(func() { mcpHTTPClient = newMCPHTTPClient() })

	err := doMCPRequest(context.Background(), srv.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "1",
		Method:  "tools/call",
	}, nil, nil, true)
	if err == nil || !strings.Contains(err.Error(), "mcp http status 502") {
		t.Fatalf("err=%v", err)
	}
}

func TestDoMCPRequest_Timeout(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	mcpHTTPClient = srv.Client()
	t.Cleanup(func() { mcpHTTPClient = newMCPHTTPClient() })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := doMCPRequest(ctx, srv.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "1",
		Method:  "tools/call",
	}, nil, nil, true)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestDoMCPRequest_ToolIsError(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"tools-call","result":{"content":[{"type":"text","text":"bad input"}],"isError":true}}`))
	}))
	defer srv.Close()

	mcpHTTPClient = srv.Client()
	t.Cleanup(func() { mcpHTTPClient = newMCPHTTPClient() })

	var result mcpCallResult
	if err := doMCPRequest(context.Background(), srv.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "tools-call",
		Method:  "tools/call",
	}, &result, nil, true); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !result.IsError {
		t.Fatalf("expected isError=true")
	}
}

func TestResolveMCPInvokeKey_RequiresEnvOutsideDev(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "")
	t.Setenv("GRATIA_MCP_ALLOW_INSECURE_PUBLISH_KEY", "")
	if _, err := resolveMCPInvokeKey(); err == nil {
		t.Fatal("expected error without key in production")
	}
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "prod-key")
	got, err := resolveMCPInvokeKey()
	if err != nil || got != "prod-key" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}

func TestClassifyMCPError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{fmtError("context deadline exceeded"), "timeout"},
		{fmtError("mcp http status 503"), "http_error"},
		{fmtError("mcp rpc error -32601: x"), "rpc_error"},
		{fmtError("mcp server x is disabled"), "server_disabled"},
		{fmtError("mcp tool add: boom"), "tool_error"},
	}
	for _, tc := range cases {
		if got := classifyMCPError(tc.err); got != tc.want {
			t.Fatalf("%v → %q want %q", tc.err, got, tc.want)
		}
	}
}

func TestHashToolArgs(t *testing.T) {
	a := hashToolArgs(json.RawMessage(`{"a":1}`))
	b := hashToolArgs(json.RawMessage(`{"a":1}`))
	c := hashToolArgs(json.RawMessage(`{"a":2}`))
	if a == "" || a != b || a == c {
		t.Fatalf("hashes a=%s b=%s c=%s", a, b, c)
	}
}

func TestRecordToolInvocation_NilQueriesNoPanic(t *testing.T) {
	args := json.RawMessage(`{"a":1}`)
	recordToolInvocation(context.Background(), nil, agents.ToolInvocationScope{
		AgentID:  uuid.New(),
		ToolName: "add",
	}, MCPToolConfig{MCPServerName: "poc", MCPToolName: "add"}, args, hashToolArgs(args), "", time.Millisecond, nil)
}

func TestRecordToolInvocation_WithQueriesRequiresDB(t *testing.T) {
	if db.Pool == nil {
		t.Skip("DATABASE_URL not configured")
	}
	ctx := context.Background()
	q := db.New(db.Pool)
	args := json.RawMessage(`{"a":1,"b":2}`)
	recordToolInvocation(ctx, q, agents.ToolInvocationScope{
		RequestID: "req-test",
		RunID:     uuid.New(),
		ToolName:  "add",
	}, MCPToolConfig{MCPServerName: "poc-python", MCPToolName: "add"}, args, hashToolArgs(args), `{"result":3}`, 12*time.Millisecond, nil)
}

type fmtError string

func (e fmtError) Error() string { return string(e) }

func TestMCPToolRunRejectsSchemaViolationBeforeCall(t *testing.T) {
	row := db.GratiaTool{
		ID:   uuid.New(),
		Name: "typed",
		Config: []byte(`{"mcp_server_name":"s","mcp_tool_name":"t","input_schema":` +
			`{"type":"object","required":["n"],"properties":{"n":{"type":"integer"}}}}`),
	}
	tool, err := MCPTool(context.Background(), nil, row)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tool.Run(context.Background(), json.RawMessage(`{"n":"not-int"}`))
	if err == nil || !strings.Contains(err.Error(), "invalid tool arguments") {
		t.Fatalf("expected schema rejection, got %v", err)
	}
}
