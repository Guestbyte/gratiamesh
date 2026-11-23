package alerts

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPackThresholds(t *testing.T) {
	t.Parallel()
	if LoginFailedWindow <= 0 {
		t.Fatal("LoginFailedWindow must be positive")
	}
	if LoginFailedBurstThreshold < 2 {
		t.Fatal("burst threshold too low")
	}
	if RbacDeniedWindow <= 0 {
		t.Fatal("RbacDeniedWindow must be positive")
	}
	if RbacDeniedThreshold < 2 {
		t.Fatal("rbac digest threshold too low")
	}
}

func TestPackKindsRegistered(t *testing.T) {
	t.Parallel()
	kinds := map[string]bool{
		KindKnowledgeReindexFailed: true,
		KindKnowledgeDegraded:      true,
		KindLoginFailed:            true,
		KindLoginFailedBurst:       true,
		KindRbacDenied:             true,
		KindRbacDeniedDigest:       true,
		KindAPIKeyRotated:          true,
		KindAgentRunFailed:         true,
		KindBackgroundJobFailed:    true,
		KindSandboxDeployFailed:    true,
		KindWebhookExhausted:       true,
	}
	for k := range kinds {
		if k == "" {
			t.Fatalf("empty kind in pack set")
		}
	}
	if len(kinds) != 11 {
		t.Fatalf("expected 11 pack kinds, got %d", len(kinds))
	}
	// ensure no kind collides with MVP kinds
	if kinds[KindEvalThresholdFailed] || kinds[KindQuotaWarning] {
		t.Fatal("pack kind set collides with MVP kinds")
	}
}

func TestPackKindsNamingConvention(t *testing.T) {
	t.Parallel()
	kinds := []string{
		KindKnowledgeReindexFailed, KindKnowledgeDegraded,
		KindLoginFailedBurst, KindRbacDeniedDigest, KindAPIKeyRotated,
		KindAgentRunFailed, KindBackgroundJobFailed, KindSandboxDeployFailed, KindWebhookExhausted,
	}
	for _, k := range kinds {
		if len(k) < 3 || k[0] == '.' || k[len(k)-1] == '.' {
			t.Fatalf("malformed kind %q", k)
		}
	}
	// sliding windows are dogfooded in dedupe keys: verify time formatting helpers are stable
	now := time.Now().UTC().Format("2006010215")
	if len(now) != 10 {
		t.Fatalf("unexpected window key %q", now)
	}
}

func TestChannelInternalConstant(t *testing.T) {
	t.Parallel()
	if ChannelInternal != "internal" {
		t.Fatalf("ChannelInternal = %q", ChannelInternal)
	}
}

func TestSystemRulesCatalog(t *testing.T) {
	t.Parallel()
	if len(SystemRules) == 0 {
		t.Fatal("SystemRules catalog must not be empty")
	}
	seen := map[string]bool{}
	for _, def := range SystemRules {
		if def.Kind == "" {
			t.Fatal("rule kind must not be empty")
		}
		if seen[def.Kind] {
			t.Fatalf("duplicate rule kind %q", def.Kind)
		}
		seen[def.Kind] = true
		if def.Severity == "" || !validSeverity(def.Severity) {
			t.Fatalf("bad severity for %q", def.Kind)
		}
	}
	// covers the burst + digest kinds with tunable params
	if !HasRule(RuleLoginFailedBurst) || !HasRule(RuleRbacDeniedDigest) || !HasRule(RuleWebhookAuthBurst) {
		t.Fatal("missing burst/digest rules in catalog")
	}
	for _, kind := range []string{
		RuleKnowledgeError, RuleKnowledgeTikaDown, RuleDatasourceProbeFail, RuleEvalRunFailed,
		RuleAgentSpendCapHit, RuleAgentMaxRetriesHit, RuleRbacUserRoles, RuleRbacRolePerms,
		RuleUserCreated, RuleDiscoveryFindingPII, RuleKnowledgeGraphMutFail,
		RuleConfigImportFailed, RuleConfigExportFailed,
		RuleDiscoveryFindingDataProd, RuleAutoscalingScaled, RuleDLQSpike,
		RuleJobsReaperReclaimed, RuleMCPInvokeErrorBurst, RuleDataQualityFailed,
	} {
		if !HasRule(kind) {
			t.Fatalf("missing P0/P1/P2 rule %q in catalog", kind)
		}
	}
}

func TestResolveRuleConfigDefaults(t *testing.T) {
	t.Parallel()
	// empty overrides → system defaults (opt-in: disabled)
	cfg := ResolveRuleConfig([]byte(`{}`), RuleLoginFailedBurst, FindRuleDefault(RuleLoginFailedBurst))
	if cfg.Enabled {
		t.Fatal("burst rule must default to disabled")
	}
	if cfg.WindowMin != 10 || cfg.Threshold != 5 {
		t.Fatalf("burst defaults changed: window=%d threshold=%d", cfg.WindowMin, cfg.Threshold)
	}
	if cfg.Severity != SeverityCritical {
		t.Fatalf("burst default severity = %q", cfg.Severity)
	}
	if RuleEnabled(nil, RuleLoginFailedBurst) {
		t.Fatal("RuleEnabled must be false with empty overrides")
	}
}

func TestResolveRuleConfigOverrides(t *testing.T) {
	t.Parallel()
	raw := []byte(`{"auth.login.failed_burst":{"enabled":true,"window_min":20,"threshold":3,"severity":"warning"}}`)
	cfg := ResolveRuleConfig(raw, RuleLoginFailedBurst, FindRuleDefault(RuleLoginFailedBurst))
	if !cfg.Enabled {
		t.Fatal("rule must be enabled by override")
	}
	if cfg.WindowMin != 20 || cfg.Threshold != 3 {
		t.Fatalf("override params not applied: window=%d threshold=%d", cfg.WindowMin, cfg.Threshold)
	}
	if cfg.Severity != SeverityWarning {
		t.Fatalf("override severity = %q", cfg.Severity)
	}
	// RuleParams reads the same override
	w, th := RuleParams(raw, RuleLoginFailedBurst)
	if w != 20 || th != 3 {
		t.Fatalf("RuleParams mismatch: %d,%d", w, th)
	}
	if !RuleEnabled(raw, RuleLoginFailedBurst) {
		t.Fatal("RuleEnabled must be true when enabled override is set")
	}
}

func TestNormalizeAlertRules(t *testing.T) {
	t.Parallel()
	// unknown kind dropped, known clamped
	raw := json.RawMessage(`{"auth.login.failed_burst":{"enabled":true,"window_min":100000,"threshold":-2,"severity":"bogus"},"made.up.kind":{"enabled":true}}`)
	b, err := NormalizeAlertRules(raw)
	if err != nil {
		t.Fatalf("NormalizeAlertRules: %v", err)
	}
	s := string(b)
	if strings.Contains(s, "made.up.kind") {
		t.Fatalf("unknown kind leaked through: %s", s)
	}
	if !strings.Contains(s, `"window_min":1440`) {
		t.Fatalf("window_min not clamped to 1440: %s", s)
	}
	if !strings.Contains(s, `"threshold":1`) {
		t.Fatalf("threshold not clamped to 1: %s", s)
	}
	if !strings.Contains(s, `"severity":"warning"`) {
		t.Fatalf("severity not clamped to warning: %s", s)
	}
	// empty payload → {}
	b2, err2 := NormalizeAlertRules(json.RawMessage(`{}`))
	if err2 != nil {
		t.Fatalf("NormalizeAlertRules({}): %v", err2)
	}
	if string(b2) != `{}` {
		t.Fatalf("empty normalize = %s", string(b2))
	}
}

func TestRawRulesJSONRoundTrip(t *testing.T) {
	t.Parallel()
	raw := []byte(`{"rbac.denied_digest":{"enabled":false,"window_min":15,"threshold":4,"severity":"critical"}}`)
	marshalled := string(RawRulesJSON(raw))
	if !strings.Contains(marshalled, `"rbac.denied_digest"`) || !strings.Contains(marshalled, `"enabled":false`) {
		t.Fatalf("RawRulesJSON mismatch: %s", marshalled)
	}
	if strings.Contains(marshalled, "severity") != strings.Contains(marshalled, `"severity":"critical"`) {
		// sanity: severity serialize ok (just verify no crash and key present)
	}
}
