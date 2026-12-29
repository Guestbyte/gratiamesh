package workspace

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestCustomImageTemplates_ValidationAndResolution(t *testing.T) {
	t.Setenv("GRATIA_AGENT_SANDBOX_IMAGE", "docker.io/guestbyte/gratiamesh-agent-sandbox:0.42.0")

	gs := DefaultGlobalSettings()
	gs.Images = map[string]string{
		"python-ml": "ghcr.io/guestbyte/sandbox-ml:1.2.3",
	}
	gs.TemplateDescriptions = map[string]string{
		"python-ml": "Python 3.12 + scikit-learn + pandas",
	}
	gs.AllowedTemplates = []string{"default", "python-ml"}

	if err := ValidateGlobalSettings(&gs); err != nil {
		t.Fatalf("ValidateGlobalSettings valid: %v", err)
	}
	// Custom template must NOT be overridden by GRATIA_AGENT_SANDBOX_IMAGE env var.
	if got := gs.ResolveImage("python-ml"); got != "ghcr.io/guestbyte/sandbox-ml:1.2.3" {
		t.Fatalf("ResolveImage(python-ml) = %q", got)
	}
	if got := gs.ResolveImage("default"); got != "docker.io/guestbyte/gratiamesh-agent-sandbox:0.42.0" {
		t.Fatalf("ResolveImage(default) = %q", got)
	}

	cfg := Config{Enabled: true, Template: "python-ml", Lifecycle: LifecycleConversation, Network: NetworkConfig{Mode: NetworkModeNone}, ApprovalMode: ApprovalBalanced}
	if err := ValidateConfig(&cfg, gs); err != nil {
		t.Fatalf("ValidateConfig custom template: %v", err)
	}

	// Unregistered template must fail.
	badCfg := Config{Enabled: true, Template: "unknown-tpl"}
	if err := ValidateConfig(&badCfg, gs); err == nil {
		t.Fatalf("expected error for unregistered template")
	}

	// Invalid image ref must fail.
	badGS := DefaultGlobalSettings()
	badGS.Images = map[string]string{"bad": "image; rm -rf /"}
	if err := ValidateGlobalSettings(&badGS); err == nil {
		t.Fatalf("expected error for malicious image ref")
	}

	tpls := gs.AvailableTemplates()
	if len(tpls) != 2 || tpls[0].Name != "default" || tpls[1].Name != "python-ml" || !tpls[1].Allowed {
		t.Fatalf("AvailableTemplates = %+v", tpls)
	}
}

func TestGitVaultBindings_ValidationAndPermissionExpansion(t *testing.T) {
	gs := DefaultGlobalSettings()
	gs.InternetEnabled = true
	secID := uuid.New().String()

	// Requires internet mode.
	cfgNoNet := Config{
		Enabled:          true,
		Network:          NetworkConfig{Mode: NetworkModeNone},
		GitVaultBindings: []GitVaultBinding{{Host: "github.com", VaultSecretID: secID}},
	}
	if err := ValidateConfig(&cfgNoNet, gs); err == nil {
		t.Fatalf("expected error when network.mode=none")
	}

	// Valid internet binding.
	cfgOK := Config{
		Enabled: true,
		Network: NetworkConfig{Mode: NetworkModeInternet},
		GitVaultBindings: []GitVaultBinding{{
			Host:            "GitHub.com.",
			VaultSecretID:   secID,
			AllowedPrefixes: []string{"Guestbyte/"},
		}},
	}
	if err := ValidateConfig(&cfgOK, gs); err != nil {
		t.Fatalf("ValidateConfig valid binding: %v", err)
	}
	if cfgOK.GitVaultBindings[0].Host != "github.com" || cfgOK.GitVaultBindings[0].Username != "x-access-token" {
		t.Fatalf("normalized binding = %+v", cfgOK.GitVaultBindings[0])
	}

	prev := Config{Enabled: true, Network: NetworkConfig{Mode: NetworkModeInternet}}
	if !ExpandsPermissions(prev, cfgOK) {
		t.Fatalf("adding git_vault_bindings must expand permissions")
	}
}

func TestRoutineExecutionContext(t *testing.T) {
	if isR, allow := RoutineExecutionFromContext(context.Background()); isR || allow {
		t.Fatalf("background ctx should not be routine")
	}
	ctx := WithRoutineExecution(context.Background(), true)
	if isR, allow := RoutineExecutionFromContext(ctx); !isR || !allow {
		t.Fatalf("expected routine=true allow=true")
	}
}
