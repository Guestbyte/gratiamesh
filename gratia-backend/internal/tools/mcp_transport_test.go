package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestDoMCPRequest_SendsAcceptAndBearer(t *testing.T) {
	var gotAccept, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"1","result":{}}`))
	}))
	defer srv.Close()
	mcpHTTPClient = srv.Client()
	t.Cleanup(func() { mcpHTTPClient = newMCPHTTPClient() })

	cfg := []byte(`{"auth_type":"bearer","auth_secret":"aim_testtoken"}`)
	err := doMCPRequest(context.Background(), srv.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0", ID: "1", Method: "tools/list",
	}, nil, cfg, false)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if gotAccept != mcpAcceptHeader {
		t.Fatalf("Accept=%q want %q", gotAccept, mcpAcceptHeader)
	}
	if gotAuth != "Bearer aim_testtoken" {
		t.Fatalf("Authorization=%q", gotAuth)
	}
}

func TestDoMCPRequest_RejectsMissingAcceptOnStrictServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"x","result":{}}`))
	}))
	defer srv.Close()
	mcpHTTPClient = srv.Client()
	t.Cleanup(func() { mcpHTTPClient = newMCPHTTPClient() })

	err := doMCPRequest(context.Background(), srv.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0", ID: "x", Method: "ping",
	}, nil, nil, false)
	if err != nil {
		t.Fatalf("expected 200 with Accept dual, got %v", err)
	}
}

func TestReadMCPSSEBody_MatchesID(t *testing.T) {
	body := strings.Join([]string{
		"data: {\"jsonrpc\":\"2.0\",\"id\":\"a\",\"result\":{\"n\":1}}",
		"",
		"data: {\"jsonrpc\":\"2.0\",\"id\":\"tools-call\",\"result\":{\"content\":[{\"type\":\"text\",\"text\":\"ok\"}],\"isError\":false}}",
		"",
	}, "\n")
	got, err := readMCPSSEBody(strings.NewReader(body), "tools-call")
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	var result mcpCallResult
	if err := decodeMCPRPCPayload(got, "tools-call", &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Content) == 0 || result.Content[0].Text != "ok" {
		t.Fatalf("result=%+v", result)
	}
}

func TestDoMCPRequest_CapturesSessionID(t *testing.T) {
	mcpInitCache = sync.Map{}
	mcpSessionCache = sync.Map{}
	t.Cleanup(func() {
		mcpInitCache = sync.Map{}
		mcpSessionCache = sync.Map{}
	})

	var sessionCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mcpJSONRPCRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "initialize" {
			w.Header().Set(headerMCPSessionID, "sess-abc")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"initialize","result":{}}`))
			return
		}
		if req.Method == "tools/call" {
			if r.Header.Get(headerMCPSessionID) != "sess-abc" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			sessionCalls++
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"tools-call","result":{"content":[{"type":"text","text":"y"}],"isError":false}}`))
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	mcpHTTPClient = srv.Client()
	t.Cleanup(func() { mcpHTTPClient = newMCPHTTPClient() })

	ctx := context.Background()
	if err := initializeMCP(ctx, "s", srv.URL, nil, false); err != nil {
		t.Fatalf("init: %v", err)
	}
	var out mcpCallResult
	if err := doMCPRequest(ctx, srv.URL, mcpJSONRPCRequest{
		JSONRPC: "2.0", ID: "tools-call", Method: "tools/call",
		Params: map[string]interface{}{"name": "memory_query", "arguments": map[string]interface{}{}},
	}, &out, nil, false); err != nil {
		t.Fatalf("call: %v", err)
	}
	if sessionCalls != 1 {
		t.Fatalf("sessionCalls=%d", sessionCalls)
	}
}
