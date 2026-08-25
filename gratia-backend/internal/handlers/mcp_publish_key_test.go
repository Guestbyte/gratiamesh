package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecureStringEqual(t *testing.T) {
	if !secureStringEqual("abc", "abc") {
		t.Fatal("equal strings")
	}
	if secureStringEqual("abc", "abd") {
		t.Fatal("different strings")
	}
	if secureStringEqual("abc", "ab") {
		t.Fatal("different lengths")
	}
}

func TestResolveMCPPublishKeyProductionRequiresEnv(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "")
	t.Setenv("GRATIA_MCP_ALLOW_INSECURE_PUBLISH_KEY", "")
	if _, err := resolveMCPPublishKey(); err == nil {
		t.Fatal("expected error when key missing in production")
	}
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "prod-secret")
	got, err := resolveMCPPublishKey()
	if err != nil || got != "prod-secret" {
		t.Fatalf("got %q err=%v", got, err)
	}
}

func TestResolveMCPPublishKeyDevFallback(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "")
	got, err := resolveMCPPublishKey()
	if err != nil || got != "dev-mcp-key" {
		t.Fatalf("got %q err=%v", got, err)
	}
}

func TestMCPInternalKeyMiddleware(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "test-key")
	h := MCPInternalKeyMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Gratia-MCP-Key", "test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.Header.Set("X-Gratia-MCP-Key", "wrong")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", rec2.Code)
	}
}
