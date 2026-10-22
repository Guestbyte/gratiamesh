package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

const validInitializeReply = `{"jsonrpc":"2.0","id":"probe","result":{"protocolVersion":"2025-03-26","capabilities":{},"serverInfo":{"name":"mock","version":"1.0"}}}`

func allowPrivateMCPTestURL(t *testing.T, raw string) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRATIA_MCP_ALLOWED_PRIVATE_HOSTS", u.Host)
}

func TestProbeMCPServer_ReachableInitializeWithoutSharedSecrets(t *testing.T) {
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "test-probe-key")
	seen := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = true
		if got := r.Header.Get(HeaderMCPKey); got != "" {
			t.Errorf("probe must not send %s, got %q", HeaderMCPKey, got)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("probe must not send Authorization, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(validInitializeReply))
	}))
	defer srv.Close()
	allowPrivateMCPTestURL(t, srv.URL)

	if err := ProbeMCPServer(context.Background(), srv.URL, 2*time.Second); err != nil {
		t.Fatalf("expected reachable, got error: %v", err)
	}
	if !seen {
		t.Fatal("probe request was not received")
	}
}

func TestProbeMCPServerRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", mcpProbeMaxResponseBytes+1)))
	}))
	defer server.Close()
	allowPrivateMCPTestURL(t, server.URL)
	if err := ProbeMCPServer(context.Background(), server.URL, time.Second); err == nil || !strings.Contains(err.Error(), "response too large") {
		t.Fatalf("expected response limit error, got %v", err)
	}
}

func TestProbeMCPServer_InvalidInitializeResponses(t *testing.T) {
	cases := map[string]string{
		"empty object":             `{}`,
		"wrong version":            `{"jsonrpc":"1.0","id":"probe","result":{"protocolVersion":"2025-03-26","capabilities":{},"serverInfo":{"name":"mock","version":"1"}}}`,
		"wrong id":                 `{"jsonrpc":"2.0","id":"other","result":{"protocolVersion":"2025-03-26","capabilities":{},"serverInfo":{"name":"mock","version":"1"}}}`,
		"missing result":           `{"jsonrpc":"2.0","id":"probe"}`,
		"missing protocol version": `{"jsonrpc":"2.0","id":"probe","result":{"capabilities":{},"serverInfo":{"name":"mock","version":"1"}}}`,
		"missing server info":      `{"jsonrpc":"2.0","id":"probe","result":{"protocolVersion":"2025-03-26","capabilities":{}}}`,
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(reply))
			}))
			defer srv.Close()
			allowPrivateMCPTestURL(t, srv.URL)
			if err := ProbeMCPServer(context.Background(), srv.URL, time.Second); err == nil {
				t.Fatal("expected malformed initialize response to fail")
			}
		})
	}
}

func TestProbeMCPServer_UnreachableErrorIsSanitized(t *testing.T) {
	secretURL := "http://user:password@127.0.0.1:1/mcp?token=query-secret"
	err := ProbeMCPServer(context.Background(), secretURL, time.Second)
	if err == nil {
		t.Fatal("expected error for unreachable server")
	}
	for _, secret := range []string{"user", "password", "query-secret", "token="} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error exposed URL secret %q: %v", secret, err)
		}
	}
}

func TestProbeMCPServer_DoesNotFollowRedirects(t *testing.T) {
	destinationCalled := false
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		destinationCalled = true
		_, _ = w.Write([]byte(validInitializeReply))
	}))
	defer destination.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", destination.URL)
		w.WriteHeader(http.StatusFound)
	}))
	defer redirect.Close()
	allowPrivateMCPTestURL(t, redirect.URL)

	err := ProbeMCPServer(context.Background(), redirect.URL, time.Second)
	if err == nil || !strings.Contains(err.Error(), "HTTP status 302") {
		t.Fatalf("expected sanitized redirect status error, got %v", err)
	}
	if destinationCalled {
		t.Fatal("probe followed redirect to a second host")
	}
}

func TestSanitizeMCPProbeURL(t *testing.T) {
	got := SanitizeMCPProbeURL("https://user:password@example.test/mcp?token=query-secret#fragment")
	if got != "https://example.test/mcp" {
		t.Fatalf("unexpected sanitized URL %q", got)
	}
	if got := SanitizeMCPProbeURL("not a url?token=query-secret"); got != "[invalid URL]" {
		t.Fatalf("invalid URL must not be echoed, got %q", got)
	}
}

func TestBareComposeMCPKeyDefaults(t *testing.T) {
	production, err := os.ReadFile("../../../deploy/bare/docker-compose.api.yml")
	if err != nil {
		t.Fatalf("read production compose overlay: %v", err)
	}
	if strings.Contains(string(production), "${GRATIA_MCP_PUBLISH_KEY:-dev-mcp-key}") || strings.Contains(string(production), "GRATIA_MCP_PUBLISH_KEY: dev-mcp-key") {
		t.Fatal("production compose must not default the shared MCP key to dev-mcp-key")
	}
	if !strings.Contains(string(production), "${GRATIA_MCP_PUBLISH_KEY:?") {
		t.Fatal("production compose should require an explicitly configured shared MCP key")
	}
	development, err := os.ReadFile("../../../deploy/bare/docker-compose.api.dev.yml")
	if err != nil {
		t.Fatalf("read development compose overlay: %v", err)
	}
	if !strings.Contains(string(development), "${GRATIA_MCP_PUBLISH_KEY:-dev-mcp-key}") {
		t.Fatal("explicit development overlay should retain the local development fallback")
	}
}

func TestComposeInstallKeepsJWTAndMCPKeySeparate(t *testing.T) {
	raw, err := os.ReadFile("../../../deploy/compose/docker-compose.yml")
	if err != nil {
		t.Fatalf("read compose install file: %v", err)
	}
	text := string(raw)
	if strings.Contains(text, "GRATIA_MCP_PUBLISH_KEY: dev-mcp-key") || strings.Contains(text, "${GRATIA_MCP_PUBLISH_KEY:-") {
		t.Fatal("compose install must not default the shared MCP key")
	}
	if !strings.Contains(text, "${JWT_SECRET:?") || !strings.Contains(text, "${GRATIA_MCP_PUBLISH_KEY:?") {
		t.Fatal("compose install should require JWT_SECRET and GRATIA_MCP_PUBLISH_KEY from .env")
	}
	if strings.Contains(text, "GRATIA_MCP_PUBLISH_KEY: ${JWT_SECRET") {
		t.Fatal("compose install must not reuse JWT_SECRET as the MCP publish key")
	}
	if !strings.Contains(text, "profiles: [public]") || !strings.Contains(text, "GRATIA_COOKIE_SECURE: ${GRATIA_COOKIE_SECURE") {
		t.Fatal("compose install should expose public profile and cookie secure from .env")
	}
}
