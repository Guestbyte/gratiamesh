package workspace

import "testing"

func TestValidateConfigClampsLimitsAndLegacyTemplates(t *testing.T) {
	gs := DefaultGlobalSettings()
	for _, legacy := range []string{"", TemplateDefault, TemplateGeneral, TemplatePythonData} {
		cfg := Config{
			Enabled:      true,
			Template:     legacy,
			ApprovalMode: ApprovalBalanced,
			Limits: LimitsConfig{
				CommandTimeoutSeconds: 9999,
				IdleMinutes:           120,
			},
		}
		if err := ValidateConfig(&cfg, gs); err != nil {
			t.Fatalf("legacy template %q: unexpected error: %v", legacy, err)
		}
		if cfg.Template != TemplateDefault {
			t.Fatalf("legacy template %q: expected normalized %q, got %q", legacy, TemplateDefault, cfg.Template)
		}
		if cfg.Limits.CommandTimeoutSeconds != gs.MaxCommandTimeoutSeconds {
			t.Fatalf("expected timeout clamped to %d, got %d", gs.MaxCommandTimeoutSeconds, cfg.Limits.CommandTimeoutSeconds)
		}
		if cfg.Limits.IdleMinutes != gs.DefaultIdleMinutes {
			t.Fatalf("expected idle clamped to %d, got %d", gs.DefaultIdleMinutes, cfg.Limits.IdleMinutes)
		}
	}

	unknown := Config{Enabled: true, Template: "node-heavy"}
	if err := ValidateConfig(&unknown, gs); err == nil {
		t.Fatalf("expected error for unknown template")
	}

	badNet := Config{Enabled: true, Template: TemplateDefault, Network: NetworkConfig{Mode: "web"}}
	if err := ValidateConfig(&badNet, gs); err == nil {
		t.Fatalf("expected error for unsupported network mode")
	}
}

func TestInternetAdminSwitchOverridesAgent(t *testing.T) {
	gsOff := DefaultGlobalSettings()
	cfg := ParseConfig([]byte(`{"enabled":true,"template":"general","network":{"mode":"internet"}}`))
	if cfg.Template != TemplateDefault {
		t.Fatalf("ParseConfig must map legacy general -> default, got %q", cfg.Template)
	}
	if err := ValidateConfig(&cfg, gsOff); err == nil {
		t.Fatalf("expected error enabling internet when global internet_enabled=false")
	}
	if got := gsOff.EffectiveNetworkMode(cfg); got != NetworkModeNone {
		t.Fatalf("admin off must force EffectiveNetworkMode=none, got %q", got)
	}

	gsOn := DefaultGlobalSettings()
	gsOn.InternetEnabled = true
	if err := ValidateConfig(&cfg, gsOn); err != nil {
		t.Fatalf("expected internet allowed when admin enabled it: %v", err)
	}
	if got := gsOn.EffectiveNetworkMode(cfg); got != NetworkModeInternet {
		t.Fatalf("expected EffectiveNetworkMode=internet when both admin and agent enabled, got %q", got)
	}

	cfgNone := ParseConfig([]byte(`{"enabled":true,"network":{"mode":"none"}}`))
	if got := gsOn.EffectiveNetworkMode(cfgNone); got != NetworkModeNone {
		t.Fatalf("agent opt-out must stay none even when admin enabled internet, got %q", got)
	}
}

func TestParseGlobalSettingsNormalizesLegacyTemplates(t *testing.T) {
	gs := ParseGlobalSettings([]byte(`{"enabled":true,"internet_enabled":true,"allowed_templates":["general","python-data"]}`))
	if !gs.InternetEnabled {
		t.Fatalf("expected internet_enabled=true")
	}
	if len(gs.AllowedTemplates) != 1 || gs.AllowedTemplates[0] != TemplateDefault {
		t.Fatalf("expected legacy allowed_templates normalized to [default], got %v", gs.AllowedTemplates)
	}
	if img := gs.ResolveImage("python-data"); img != DefaultImage {
		t.Fatalf("expected DefaultImage %q, got %q", DefaultImage, img)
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
	netOn := on
	netOn.Network.Mode = NetworkModeInternet
	if !ExpandsPermissions(on, netOn) {
		t.Fatalf("enabling internet must require sandboxes.agent_enable")
	}
}

func TestRedactSecrets(t *testing.T) {
	in := "Authorization: Bearer supersecrettoken123456 and key sk-abcdef12345678901234"
	out := redactSecrets(in)
	if out == in {
		t.Fatalf("expected secrets redacted, got %q", out)
	}
}
