package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMCPHTTPClientBlocksPrivateHostsUnlessExplicitlyAllowed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	t.Setenv("GRATIA_MCP_ALLOWED_PRIVATE_HOSTS", "")

	request, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newMCPHTTPClientForURL(server.URL, time.Second).Do(request); err == nil {
		t.Fatal("expected private MCP endpoint to be blocked by default")
	}

	t.Setenv("GRATIA_MCP_ALLOWED_PRIVATE_HOSTS", request.URL.Host)
	response, err := newMCPHTTPClientForURL(server.URL, time.Second).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("status=%d, want 204", response.StatusCode)
	}
}

func TestMCPHTTPClientRequiresExactHostPortForPrivateAllowlist(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	host := strings.Split(request.URL.Host, ":")[0]
	t.Setenv(envAllowedPrivateMCPHosts, host)
	if _, err := newMCPHTTPClientForURL(server.URL, time.Second).Do(request); err == nil {
		t.Fatal("host-only exception must not permit private endpoints on arbitrary ports")
	}
}

func TestMCPAuthTypeFromConfig(t *testing.T) {
	cases := map[string]string{
		"":                                 "",
		`{}`:                               "",
		`not json`:                         "",
		`{"auth_type":"gratia_key"}`:       "gratia_key",
		`{"auth_type":"  Gratia_Key  "}`:   "gratia_key",
		`{"auth_type":"bearer"}`:           "bearer",
		`{"auth_type":"none","phase":"2"}`: "none",
		`{"sandbox":"poc-python"}`:         "",
	}
	for raw, want := range cases {
		var in []byte
		if raw != "" {
			in = []byte(raw)
		}
		if got := mcpAuthTypeFromConfig(in); got != want {
			t.Errorf("mcpAuthTypeFromConfig(%q)=%q want %q", raw, got, want)
		}
	}
}

func TestShouldSendPlatformKey(t *testing.T) {
	t.Setenv(envK8sNamespace, "")
	t.Setenv(envPlatformKeyHosts, "")

	cases := []struct {
		name   string
		url    string
		config string
		want   bool
	}{
		// Platform runners deployed by the sandbox operator (operator.InternalMCPURL).
		{"operator runner fqdn", "http://poc-go.gratiamesh.svc.cluster.local:8080/mcp", "", true},
		{"seed demo runner", "http://gratiamesh-mcp-poc.gratiamesh.svc.cluster.local:8080/mcp", `{"phase":"-1","sandbox":"poc-python"}`, true},
		{"operator runner short svc", "http://poc-go.gratiamesh.svc:8080/mcp", "", true},
		{"trailing dot fqdn", "http://poc-go.gratiamesh.svc.cluster.local.:8080/mcp", "", true},
		{"uppercase host", "http://POC-GO.GRATIAMESH.SVC.CLUSTER.LOCAL:8080/mcp", "", true},

		// External / remote servers never get the key.
		{"third party https", "https://mcp.example.com/mcp", "", false},
		{"remote url sandbox (F2)", "http://10.0.0.7:8080/mcp", "", false},
		{"ai-memory compose", "http://ai-memory:49374/mcp", "", false},
		{"loopback", "http://127.0.0.1:9000/mcp", "", false},
		{"other namespace", "http://poc.other.svc.cluster.local:8080/mcp", "", false},
		// Same namespace but not the operator runner shape (http + :8080).
		{"third-party service in namespace (ai-memory)", "http://gratiamesh-ai-memory.gratiamesh.svc.cluster.local:49374/mcp", "", false},
		{"namespace host without port", "http://poc.gratiamesh.svc.cluster.local/mcp", "", false},
		{"namespace host https", "https://poc.gratiamesh.svc.cluster.local:8080/mcp", "", false},
		{"lookalike suffix", "http://evil.gratiamesh.svc.cluster.local.attacker.test/mcp", "", false},
		{"bare suffix only", "http://gratiamesh.svc.cluster.local:8080/mcp", "", false},
		{"namespace as subdomain", "http://x.notgratiamesh.svc.cluster.local:8080/mcp", "", false},
		{"userinfo rejected", "http://user:pass@poc.gratiamesh.svc.cluster.local:8080/mcp", "", false},
		{"empty url", "", "", false},
		{"garbage url", "://%%", "", false},

		// Explicit override in mcp_servers.config wins over the host rule.
		{"explicit gratia_key external", "http://127.0.0.1:9000/mcp", `{"auth_type":"gratia_key"}`, true},
		{"explicit none on platform host", "http://poc.gratiamesh.svc.cluster.local:8080/mcp", `{"auth_type":"none"}`, false},
		{"explicit bearer on platform host", "http://poc.gratiamesh.svc.cluster.local:8080/mcp", `{"auth_type":"bearer"}`, false},
		{"unknown auth_type fails closed", "http://poc.gratiamesh.svc.cluster.local:8080/mcp", `{"auth_type":"whatever"}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg []byte
			if tc.config != "" {
				cfg = []byte(tc.config)
			}
			if got := shouldSendPlatformKey(tc.url, cfg); got != tc.want {
				t.Fatalf("shouldSendPlatformKey(%q, %s)=%t want %t", tc.url, tc.config, got, tc.want)
			}
		})
	}
}

func TestShouldSendPlatformKey_DockerOperator(t *testing.T) {
	t.Setenv(envK8sNamespace, "")
	t.Setenv(envPlatformKeyHosts, "")
	t.Setenv(envSandboxOperator, "docker")
	if !shouldSendPlatformKey("http://gratiamesh-mcp-prueba2:8080/mcp", nil) {
		t.Fatal("docker-managed runner host must be treated as platform runner")
	}
	if shouldSendPlatformKey("http://gratiamesh-mcp-prueba2:49374/mcp", nil) {
		t.Fatal("wrong port must not match docker runner")
	}
	t.Setenv(envSandboxOperator, "")
	if shouldSendPlatformKey("http://gratiamesh-mcp-prueba2:8080/mcp", nil) {
		t.Fatal("without GRATIA_SANDBOX_OPERATOR=docker, bare hostname must not auto-trust")
	}
}

func TestShouldSendPlatformKey_CustomNamespace(t *testing.T) {
	t.Setenv(envK8sNamespace, "Tenant-A")
	t.Setenv(envPlatformKeyHosts, "")
	if !shouldSendPlatformKey("http://poc.tenant-a.svc.cluster.local:8080/mcp", nil) {
		t.Fatal("runner in GRATIA_K8S_NAMESPACE must get the key")
	}
	if shouldSendPlatformKey("http://poc.gratiamesh.svc.cluster.local:8080/mcp", nil) {
		t.Fatal("default namespace must not match once GRATIA_K8S_NAMESPACE is overridden")
	}
}

func TestShouldSendPlatformKey_ExtraHosts(t *testing.T) {
	t.Setenv(envK8sNamespace, "")
	t.Setenv(envPlatformKeyHosts, " mcp-runner , .runners.internal., 10.0.0.9:8080 , [fd00::7], [fd00::8]:9000, fd00::9 ,")
	cases := map[string]bool{
		"http://mcp-runner:8080/mcp":            true,
		"http://MCP-RUNNER/mcp":                 true,
		"http://a.runners.internal/mcp":         true,
		"http://runners.internal/mcp":           false, // suffix entries need a label before them
		"http://xrunners.internal/mcp":          false,
		"http://10.0.0.9:9999/mcp":              true, // host:port entry matches on host
		"http://mcp-runner.attacker.test/mcp":   false,
		"https://api.example.com/mcp":           false,
		"http://mcp-runner.evil/mcp":            false,
		"http://other.gratiamesh.svc:8080/mcp":  true, // namespace rule still applies
		"http://notlisted.example.internal/mcp": false,
		"http://[fd00::7]:9100/mcp":             true, // bracketed entry without port
		"http://[fd00::8]:9000/mcp":             true, // bracketed entry with port
		"http://[fd00::9]/mcp":                  true, // bare IPv6 entry
		"http://[fd00::10]/mcp":                 false,
	}
	for u, want := range cases {
		if got := shouldSendPlatformKey(u, nil); got != want {
			t.Errorf("shouldSendPlatformKey(%q)=%t want %t", u, got, want)
		}
	}
}

// newHeaderRecordingMCPServer answers initialize + tools/call and records the
// platform-key header of every request.
func newHeaderRecordingMCPServer(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get(HeaderMCPKey))
		mu.Unlock()
		var req mcpJSONRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"initialize","result":{}}`))
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/call":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"admin-test","result":{"content":[{"type":"text","text":"ok"}],"isError":false}}`))
		default:
			t.Errorf("unexpected method %q", req.Method)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), keys...)
	}
}

func resetMCPClientState(t *testing.T, client *http.Client) {
	t.Helper()
	mcpInitCache = sync.Map{}
	mcpHTTPClient = client
	t.Cleanup(func() {
		mcpInitCache = sync.Map{}
		mcpHTTPClient = newMCPHTTPClient()
	})
}

func TestInvokeMCPToolAtURL_ExternalServerDoesNotReceivePlatformKey(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "super-secret-platform-key")
	t.Setenv(envPlatformKeyHosts, "")
	srv, keys := newHeaderRecordingMCPServer(t)
	resetMCPClientState(t, srv.Client())

	out, err := InvokeMCPToolAtURL(context.Background(), srv.URL, "echo", json.RawMessage(`{}`), 2000)
	if err != nil || out != "ok" {
		t.Fatalf("invoke: out=%q err=%v", out, err)
	}
	got := keys()
	if len(got) != 3 {
		t.Fatalf("expected initialize + notifications + tools/call, got %d requests", len(got))
	}
	for i, k := range got {
		if k != "" {
			t.Fatalf("request %d leaked platform key to external server: %q", i, k)
		}
	}
}

func TestInvokeMCPToolAtURL_PlatformRunnerReceivesKey(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "super-secret-platform-key")
	t.Setenv(envPlatformKeyHosts, "127.0.0.1")
	srv, keys := newHeaderRecordingMCPServer(t)
	resetMCPClientState(t, srv.Client())

	if _, err := InvokeMCPToolAtURL(context.Background(), srv.URL, "echo", json.RawMessage(`{}`), 2000); err != nil {
		t.Fatalf("invoke: %v", err)
	}
	for i, k := range keys() {
		if k != "super-secret-platform-key" {
			t.Fatalf("request %d: platform runner must receive the key, got %q", i, k)
		}
	}
}

// External servers must keep working on production installs that have no
// GRATIA_MCP_PUBLISH_KEY: the key is not even resolved when it is not sent.
func TestInvokeMCPToolAtURL_ExternalServerWorksWithoutPublishKey(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "")
	t.Setenv("GRATIA_MCP_ALLOW_INSECURE_PUBLISH_KEY", "")
	t.Setenv(envPlatformKeyHosts, "")
	srv, _ := newHeaderRecordingMCPServer(t)
	resetMCPClientState(t, srv.Client())

	if _, err := InvokeMCPToolAtURL(context.Background(), srv.URL, "echo", nil, 2000); err != nil {
		t.Fatalf("external MCP call must not require the platform key: %v", err)
	}
}

// Changing the auth decision for the same server must not reuse a cached
// initialize performed under the other mode.
func TestInitializeMCP_CacheKeyIncludesAuthMode(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "k")
	srv, keys := newHeaderRecordingMCPServer(t)
	resetMCPClientState(t, srv.Client())
	ctx := context.Background()

	for _, send := range []bool{false, false, true, true} {
		if err := initializeMCP(ctx, "srv", srv.URL, nil, send); err != nil {
			t.Fatalf("initialize(send=%t): %v", send, err)
		}
	}
	got := keys()
	if len(got) != 4 || got[0] != "" || got[1] != "" || got[2] != "k" || got[3] != "k" {
		t.Fatalf("expected init+notify per auth mode (\"\", \"\", \"k\", \"k\"), got %q", got)
	}
}

// A platform host must not be able to relay the key elsewhere via a redirect:
// the MCP client returns 3xx responses as errors instead of following them.
func TestDoMCPRequest_DoesNotFollowRedirects(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "super-secret-platform-key")
	t.Setenv(envPlatformKeyHosts, "127.0.0.1")

	var targetHits int
	var targetKey string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits++
		targetKey = r.Header.Get(HeaderMCPKey)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"initialize","result":{}}`))
	}))
	defer target.Close()

	for _, code := range []int{http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL+"/mcp", code)
		}))
		t.Setenv(envAllowedPrivateMCPHosts, strings.TrimPrefix(redirector.URL, "http://"))
		resetMCPClientState(t, newMCPHTTPClient())

		err := initializeMCP(context.Background(), "redir", redirector.URL, nil, true)
		redirector.Close()
		if err == nil || !strings.Contains(err.Error(), "redirects are not followed") {
			t.Fatalf("status %d: expected redirect error, got %v", code, err)
		}
	}
	if targetHits != 0 || targetKey != "" {
		t.Fatalf("redirect target was contacted (%d hits, key=%q)", targetHits, targetKey)
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prevOut, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(prevOut)
		log.SetFlags(prevFlags)
	})
	return &buf
}

func resetWithheldLog(t *testing.T) {
	t.Helper()
	platformKeyWithheldMu.Lock()
	platformKeyWithheldLogged = map[string]struct{}{}
	platformKeyWithheldMu.Unlock()
}

// MCP response bodies have a hard memory bound.
func TestDoMCPRequestRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", mcpMaxResponseBytes+1)))
	}))
	defer server.Close()
	resetMCPClientState(t, server.Client())
	request := mcpJSONRPCRequest{JSONRPC: "2.0", ID: "oversize", Method: "tools/call"}
	err := doMCPRequest(context.Background(), server.URL, request, nil, nil, false)
	if err == nil || !strings.Contains(err.Error(), "response too large") {
		t.Fatalf("expected response limit error, got %v", err)
	}
}

func TestInvokeMCPToolAtURLRejectsUserinfo(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"call","result":{}}`))
	}))
	defer srv.Close()
	resetMCPClientState(t, srv.Client())
	withUserInfo := strings.Replace(srv.URL, "http://", "http://alice:secret@", 1)
	if _, err := InvokeMCPToolAtURL(context.Background(), withUserInfo, "echo", nil, 1000); err == nil {
		t.Fatal("expected URL userinfo to be rejected")
	}
	if called {
		t.Fatal("userinfo-bearing URL must not reach the MCP server")
	}
}

// Direct-URL invocations must not log path or query values.
func TestInvokeMCPToolAtURL_WithheldLogIsSanitized(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv(envPlatformKeyHosts, "")
	srv, _ := newHeaderRecordingMCPServer(t)
	resetMCPClientState(t, srv.Client())
	resetWithheldLog(t)
	buf := captureLog(t)

	u := srv.URL + "/private/path?token=abc123"
	if _, err := InvokeMCPToolAtURL(context.Background(), u, "echo", nil, 2000); err != nil {
		t.Fatalf("invoke: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "event=platform_key_withheld") {
		t.Fatalf("expected withheld log line, got %q", out)
	}
	for _, secret := range []string{"private", "token=abc123"} {
		if strings.Contains(out, secret) {
			t.Fatalf("log leaked %q: %q", secret, out)
		}
	}
}

func TestLogPlatformKeyWithheld_SkipsExplicitAuthAndDedupes(t *testing.T) {
	resetWithheldLog(t)
	buf := captureLog(t)

	logPlatformKeyWithheld("ext", "https://mcp.example.com/mcp", []byte(`{"auth_type":"bearer"}`))
	if buf.Len() != 0 {
		t.Fatalf("explicit auth_type must not log, got %q", buf.String())
	}
	logPlatformKeyWithheld("ext", "https://mcp.example.com/a", nil)
	logPlatformKeyWithheld("ext", "https://mcp.example.com/b?x=1", nil) // same host → deduped
	if n := strings.Count(buf.String(), "event=platform_key_withheld"); n != 1 {
		t.Fatalf("expected 1 log line per server+host, got %d: %q", n, buf.String())
	}

	// The de-dup set is bounded.
	resetWithheldLog(t)
	for i := 0; i < maxWithheldLogEntries+50; i++ {
		logPlatformKeyWithheld(fmt.Sprintf("srv-%d", i), "https://h.example.com/mcp", nil)
	}
	platformKeyWithheldMu.Lock()
	size := len(platformKeyWithheldLogged)
	platformKeyWithheldMu.Unlock()
	if size > maxWithheldLogEntries {
		t.Fatalf("de-dup set grew past its bound: %d", size)
	}
}

// End-to-end through the agent path (MCPTool → callMCPTool): the decision is
// taken from mcp_servers.config stored in Postgres.
func TestMCPTool_AuthTypeFromServerConfigReachesHTTPLayer(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not configured")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("ping: %v", err)
	}
	q := db.New(pool)

	t.Setenv("APP_ENV", "test")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "super-secret-platform-key")
	t.Setenv(envPlatformKeyHosts, "")
	srv, keys := newHeaderRecordingMCPServer(t)

	cases := []struct {
		name    string
		config  string
		wantKey string
	}{
		{"no auth_type on external host", `{}`, ""},
		{"explicit gratia_key", `{"auth_type":"gratia_key"}`, "super-secret-platform-key"},
		{"explicit none", `{"auth_type":"none"}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetMCPClientState(t, srv.Client())
			name := "mem0-test-" + uuid.NewString()
			server, err := q.CreateMCPServer(ctx, db.CreateMCPServerParams{
				Name: name, URL: srv.URL, Enabled: true, Config: []byte(tc.config),
			})
			if err != nil {
				t.Fatalf("create mcp server: %v", err)
			}
			t.Cleanup(func() { _ = q.DeleteMCPServer(context.Background(), server.ID) })

			before := len(keys())
			tool, err := MCPTool(ctx, q, db.GratiaTool{
				ID:       uuid.New(),
				Name:     "echo",
				ToolType: "mcp",
				Config:   []byte(`{"mcp_server_name":"` + name + `","mcp_tool_name":"echo","timeout_ms":2000}`),
			})
			if err != nil {
				t.Fatalf("MCPTool: %v", err)
			}
			if out, err := tool.Run(ctx, json.RawMessage(`{}`)); err != nil || out != "ok" {
				t.Fatalf("run: out=%q err=%v", out, err)
			}
			got := keys()[before:]
			if len(got) != 3 {
				t.Fatalf("expected initialize + notifications + tools/call, got %d requests", len(got))
			}
			for i, k := range got {
				if k != tc.wantKey {
					t.Fatalf("request %d: key=%q want %q", i, k, tc.wantKey)
				}
			}
		})
	}
}
