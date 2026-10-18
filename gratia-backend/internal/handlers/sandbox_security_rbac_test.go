package handlers

import "testing"

func TestSandboxConfigNeedsSecurity(t *testing.T) {
	if sandboxConfigNeedsSecurity([]byte(`{}`)) {
		t.Fatal("empty")
	}
	if !sandboxConfigNeedsSecurity([]byte(`{"script_policy":"open"}`)) {
		t.Fatal("open")
	}
	if sandboxConfigNeedsSecurity([]byte(`{"script_policy":"standard"}`)) {
		t.Fatal("standard")
	}
	if !sandboxConfigNeedsSecurity([]byte(`{"egress":"web"}`)) {
		t.Fatal("egress web")
	}
}
