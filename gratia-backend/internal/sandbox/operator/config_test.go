package operator

import "testing"

func TestParseDeployConfigK8sNameFromURL(t *testing.T) {
	cfg := ParseDeployConfig(nil, "demo-sandbox", "http://gratiamesh-mcp-demo.gratiamesh.svc.cluster.local:8080/mcp")
	if cfg.K8sName != "gratiamesh-mcp-demo" {
		t.Fatalf("expected gratiamesh-mcp-demo, got %q", cfg.K8sName)
	}
}

func TestParseDeployConfigExplicitK8sName(t *testing.T) {
	raw := []byte(`{"k8s_name":"custom-mcp","replicas":2}`)
	cfg := ParseDeployConfig(raw, "x", "")
	if cfg.K8sName != "custom-mcp" || cfg.Replicas != 2 {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
}
