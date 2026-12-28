package workspace

import "testing"

func TestValidateConfigClampsLimits(t *testing.T) {
	gs := DefaultGlobalSettings()
	cfg := Config{
		Enabled:      true,
		Template:     TemplatePythonData,
		ApprovalMode: ApprovalBalanced,
		Limits: LimitsConfig{
			CommandTimeoutSeconds: 9999,
			IdleMinutes:           120,
		},
	}
	if err := ValidateConfig(&cfg, gs); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Limits.CommandTimeoutSeconds != gs.MaxCommandTimeoutSeconds {
		t.Fatalf("expected timeout clamped to %d, got %d", gs.MaxCommandTimeoutSeconds, cfg.Limits.CommandTimeoutSeconds)
	}
	if cfg.Limits.IdleMinutes != gs.DefaultIdleMinutes {
		t.Fatalf("expected idle clamped to %d, got %d", gs.DefaultIdleMinutes, cfg.Limits.IdleMinutes)
	}
	badNet := cfg
	badNet.Network.Mode = "web"
	if err := ValidateConfig(&badNet, gs); err == nil {
		t.Fatalf("expected network mode error in MVP")
	}
}

func TestExpandsPermissions(t *testing.T) {
	off := ParseConfig(nil)
	on := ParseConfig([]byte(`{"enabled":true,"template":"python-data","approval_mode":"strict"}`))
	if !ExpandsPermissions(off, on) {
		t.Fatalf("enabling sandbox must require sandboxes.agent_enable")
	}
	if ExpandsPermissions(on, off) {
		t.Fatalf("disabling sandbox should not require expansion")
	}
	bal := on
	bal.ApprovalMode = ApprovalBalanced
	if !ExpandsPermissions(on, bal) {
		t.Fatalf("relaxing strict->balanced must require sandboxes.agent_enable")
	}
}

func TestRedactSecrets(t *testing.T) {
	in := "Authorization: Bearer supersecrettoken123456 and key sk-abcdef12345678901234"
	out := redactSecrets(in)
	if out == in {
		t.Fatalf("expected secrets redacted, got %q", out)
	}
}
