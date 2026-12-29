package operator

import (
	"strings"
	"testing"
)

func TestEvaluateOCIRuntime(t *testing.T) {
	avail := map[string]struct{}{"runc": {}, "runsc": {}}

	rt, h, err := evaluateOCIRuntime("runsc", false, avail)
	if err != nil || rt != "runsc" || !h.GVisorAvailable || h.FallbackActive {
		t.Fatalf("runsc present: rt=%q h=%+v err=%v", rt, h, err)
	}

	noGVisor := map[string]struct{}{"runc": {}}
	rt, h, err = evaluateOCIRuntime("runsc", true, noGVisor)
	if err != nil || rt != "" || h.GVisorAvailable || !h.FallbackActive || h.EffectiveRuntime != "runc" {
		t.Fatalf("runsc missing fallback=true: rt=%q h=%+v err=%v", rt, h, err)
	}

	rt, h, err = evaluateOCIRuntime("runsc", false, noGVisor)
	if err == nil || rt != "" || h.Error == "" {
		t.Fatalf("runsc missing fallback=false should fail closed: rt=%q h=%+v err=%v", rt, h, err)
	}

	rt, h, err = evaluateOCIRuntime("", false, noGVisor)
	if err != nil || rt != "" || h.EffectiveRuntime != "runc" {
		t.Fatalf("default runtime: rt=%q h=%+v err=%v", rt, h, err)
	}
}

func TestBuildDockerWorkspaceSpec_VaultGitAndOCIRuntime(t *testing.T) {
	cfg, hostCfg, _, err := buildDockerWorkspaceSpec(WorkspaceCreateInput{
		SessionID:       "sess-uuid-1234",
		Template:        "default",
		Image:           "example/sandbox:1",
		Slot:            1,
		NetworkMode:     "internet",
		ProxyURL:        "http://egress-proxy:3128",
		VaultGitHosts:   []string{"github.com"},
		VaultProxyToken: "ephemeral-tok-xyz",
	}, "/tmp/ws", "/tmp/data", "gratiamesh_agent_sandbox_web")
	if err != nil {
		t.Fatalf("buildDockerWorkspaceSpec: %v", err)
	}
	applyDockerOCIRuntime(cfg, hostCfg, "runsc")
	if hostCfg.Runtime != "runsc" || cfg.Labels[LabelAgentOCIRuntime] != "runsc" {
		t.Fatalf("expected runsc runtime and label, got runtime=%q label=%q", hostCfg.Runtime, cfg.Labels[LabelAgentOCIRuntime])
	}
	envJoined := strings.Join(cfg.Env, "\n")
	for _, want := range []string{
		"NO_PROXY=localhost,127.0.0.1,egress-proxy",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=url.http://sess-sess-uuid-1234:ephemeral-tok-xyz@egress-proxy:3128/vault-git/github.com/.insteadOf",
		"GIT_CONFIG_VALUE_0=https://github.com/",
	} {
		if !strings.Contains(envJoined, want) {
			t.Fatalf("missing env %q in:\n%s", want, envJoined)
		}
	}
}
