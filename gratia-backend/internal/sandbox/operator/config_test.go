package operator

import "testing"

func TestParseDeployConfigK8sNameFromURL(t *testing.T) {
	cfg := ParseDeployConfig(nil, "murcia-tourism", "http://gratiamesh-mcp-murcia.gratiamesh.svc.cluster.local:8080/mcp", "python")
	if cfg.K8sName != "gratiamesh-mcp-murcia" {
		t.Fatalf("expected gratiamesh-mcp-murcia, got %q", cfg.K8sName)
	}
}

func TestParseDeployConfigExplicitK8sName(t *testing.T) {
	raw := []byte(`{"k8s_name":"custom-mcp","replicas":2}`)
	cfg := ParseDeployConfig(raw, "x", "", "python")
	if cfg.K8sName != "custom-mcp" || cfg.Replicas != 2 {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
}

func TestParseDeployConfigDefaultsAndResources(t *testing.T) {
	cfg := ParseDeployConfig(nil, "my_sandbox", "", "python")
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
	cfg = ParseDeployConfig(raw, "x", "", "python")
	if cfg.Image != "custom:1" || cfg.CPURequest != "100m" || cfg.MemoryLimit != "512Mi" || cfg.SnapshotTTLSec != "45" {
		t.Fatalf("resources cfg: %+v", cfg)
	}
}

func TestParseDeployConfigLanguageImages(t *testing.T) {
	node := ParseDeployConfig(nil, "n", "", "nodejs")
	if node.Image != "node:22-alpine" {
		t.Fatalf("nodejs image=%q", node.Image)
	}
	goCfg := ParseDeployConfig(nil, "g", "", "go")
	if goCfg.Image != DefaultGoMCPImage || goCfg.MemoryLimit != "1Gi" {
		t.Fatalf("go cfg: %+v", goCfg)
	}
	legacy := ParseDeployConfig([]byte(`{"image":"golang:1.25-alpine"}`), "g", "", "go")
	if legacy.Image != DefaultGoMCPImage {
		t.Fatalf("legacy go image not migrated: %q", legacy.Image)
	}
}

func TestDeriveK8sName(t *testing.T) {
	if got := deriveK8sName("a_b", ""); got != "gratiamesh-mcp-a-b" {
		t.Fatalf("got %q", got)
	}
}

func TestNormalizeLanguageAndRunner(t *testing.T) {
	if NormalizeLanguage("node") != "nodejs" {
		t.Fatal("node alias")
	}
	r := RunnerFor("golang")
	if r.Entrypoint != "main.go" || r.Command[0] != "/usr/local/bin/gratia-mcp-runner" {
		t.Fatalf("go runner: %+v", r)
	}
	src, err := EmbeddedRunner("nodejs")
	if err != nil || len(src) == 0 {
		t.Fatalf("nodejs embed: %v len=%d", err, len(src))
	}
	src, err = EmbeddedRunner("go")
	if err != nil || len(src) == 0 {
		t.Fatalf("go embed: %v len=%d", err, len(src))
	}
}
