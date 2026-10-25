package operator

import "testing"

func TestIsDockerManagedRunnerHost(t *testing.T) {
	if !IsDockerManagedRunnerHost("gratiamesh-mcp-prueba2") {
		t.Fatal("expected prueba2 runner")
	}
	if IsDockerManagedRunnerHost("gratiamesh-mcp-") {
		t.Fatal("empty suffix")
	}
	if IsDockerManagedRunnerHost("evil.gratiamesh-mcp-x") {
		t.Fatal("suffix lookalike")
	}
}
