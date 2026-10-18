package tools

import "testing"

func TestMCPToolAllowed(t *testing.T) {
	if !MCPToolAllowed(nil, "add") {
		t.Fatal("nil config should allow")
	}
	if !MCPToolAllowed([]byte(`{}`), "add") {
		t.Fatal("empty object should allow")
	}
	if !MCPToolAllowed([]byte(`{"allowed_tools":[]}`), "add") {
		t.Fatal("empty allowlist is ungated")
	}
	cfg := []byte(`{"allowed_tools":["add","fetch_post"]}`)
	if !MCPToolAllowed(cfg, "add") {
		t.Fatal("add should be allowed")
	}
	if MCPToolAllowed(cfg, "shell") {
		t.Fatal("shell should be denied")
	}
}
