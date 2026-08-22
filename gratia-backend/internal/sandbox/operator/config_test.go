package operator

import "testing"

func TestParseDeployConfigK8sNameFromURL(t *testing.T) {
	cfg := ParseDeployConfig(nil, "murcia-tourism", "http://gratiamesh-mcp-murcia.gratiamesh.svc.cluster.local:8080/mcp")
	if cfg.K8sName != "gratiamesh-mcp-murcia" {
		t.Fatalf("expected gratiamesh-mcp-murcia, got %q", cfg.K8sName)
	}
}

func TestParseDeployConfigExplicitK8sName(t *testing.T) {
	raw := []byte(`{"k8s_name":"custom-mcp","replicas":2}`)
	cfg := ParseDeployConfig(raw, "x", "")
	if cfg.K8sName != "custom-mcp" || cfg.Replicas != 2 {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
}

func TestParseDeployConfigDefaultsAndResources(t *testing.T) {
	cfg := ParseDeployConfig(nil, "my_sandbox", "")
	if cfg.K8sName != "gratiamesh-mcp-my-sandbox" {
		t.Fatalf("k8sName=%q", cfg.K8sName)
	}
	if cfg.Image != "python:3.12-alpine" || cfg.Replicas != 1 {
		t.Fatalf("defaults: %+v", cfg)
	}
	raw := []byte(`{
		"image":"custom:1",
		"resources":{
			"requests":{"cpu":"100m","memory":"128Mi"},
			"limits":{"cpu":"1","memory":"512Mi"}
		},
		"snapshot_ttl_sec": 45
	}`)
	cfg = ParseDeployConfig(raw, "x", "")
	if cfg.Image != "custom:1" || cfg.CPURequest != "100m" || cfg.MemoryLimit != "512Mi" || cfg.SnapshotTTLSec != "45" {
		t.Fatalf("resources cfg: %+v", cfg)
	}
}

func TestDeriveK8sName(t *testing.T) {
	if got := deriveK8sName("a_b", ""); got != "gratiamesh-mcp-a-b" {
		t.Fatalf("got %q", got)
	}
}
