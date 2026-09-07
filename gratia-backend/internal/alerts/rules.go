package alerts

import (
	"encoding/json"
	"strings"
	"time"
)

// Fixed system alert rules (PLAN_ALERTS packs 4–6). Users can toggle each rule
// and tune a limited set of params (window_min, threshold, severity) but cannot
// create new rules (D5 — no generic rule builder).
const (
	RuleKnowledgeReindexFailed   = "knowledge.reindex.failed"
	RuleKnowledgeDegraded        = "knowledge.degraded"
	RuleKnowledgeError           = "knowledge.error"
	RuleKnowledgeTikaDown        = "knowledge.ingest.tika_down"
	RuleKnowledgeGraphMutFail    = "knowledge.graph.mutation.failed"
	RuleDiscoveryFindingPII      = "discovery.finding.pii"
	RuleDiscoveryFindingDataProd = "discovery.finding.data_product"
	RuleLoginFailedBurst         = "auth.login.failed_burst"
	RuleAPIKeyRotated            = "user.api_key.rotated"
	RuleRbacDeniedDigest         = "rbac.denied_digest"
	RuleRbacUserRoles            = "rbac.user.roles_changed"
	RuleRbacRolePerms            = "rbac.role.permissions_changed"
	RuleUserCreated              = "user.created"
	RuleWebhookAuthBurst         = "webhook.inbound.auth_burst"
	RuleAgentRunFailed           = "agent_run.failed"
	RuleBackgroundJobFailed      = "background_job.failed"
	RuleSandboxDeployFailed      = "sandbox.deploy.failed"
	RuleWebhookExhausted         = "webhook.outbound.exhausted"
	RuleDatasourceProbeFail      = "datasource.probe.failed"
	RuleEvalRunFailed            = "eval.run.failed"
	RuleAgentSpendCapHit         = "agent.spend_cap.hit"
	RuleAgentMaxRetriesHit       = "agent.max_retries.hit"
	RuleConfigImportFailed       = "config.import.failed"
	RuleConfigExportFailed       = "config.export.failed"
	RuleAutoscalingScaled        = "autoscaling.scaled"
	RuleDLQSpike                 = "dlq.spike"
	RuleJobsReaperReclaimed      = "jobs.reaper.reclaimed"
	RuleMCPInvokeErrorBurst      = "mcp.invoke.error_burst"
	RuleDataQualityFailed        = "data_quality.failed"

	WindowMinMax = 24 * 60 // clamp: window at most 24h
	ThresholdMax = 10000
)

// RuleOverride is the per-kind user override stored in app_settings.alert_rules.
// All fields optional — absent = keep system default.
type RuleOverride struct {
	Enabled   *bool   `json:"enabled"`
	WindowMin *int32  `json:"window_min"`
	Threshold *int32  `json:"threshold"`
	Severity  *string `json:"severity"`
}

// RuleConfig is the resolved (defaults + overrides) config for a system rule.
type RuleConfig struct {
	Enabled   bool
	WindowMin int32
	Threshold int32
	Severity  string
}

// RuleDefault is the system catalog entry (label/desc i18n keys + defaults).
type RuleDefault struct {
	Kind      string
	LabelKey  string
	DescKey   string
	WindowMin int32
	Threshold int32
	Severity  string
}

// SystemRules is the ordered catalog of fixed rules — the only ones the UI can
// toggle/tune. No runtime add/remove (D5).
var SystemRules = []RuleDefault{
	{RuleKnowledgeReindexFailed, "alertRules.knowledgeReindexFailed", "alertRules.knowledgeReindexFailedDesc", 0, 0, SeverityWarning},
	{RuleKnowledgeDegraded, "alertRules.knowledgeDegraded", "alertRules.knowledgeDegradedDesc", 0, 0, SeverityWarning},
	{RuleKnowledgeError, "alertRules.knowledgeError", "alertRules.knowledgeErrorDesc", 0, 0, SeverityWarning},
	{RuleKnowledgeTikaDown, "alertRules.knowledgeTikaDown", "alertRules.knowledgeTikaDownDesc", 0, 0, SeverityCritical},
	{RuleKnowledgeGraphMutFail, "alertRules.knowledgeGraphMutFail", "alertRules.knowledgeGraphMutFailDesc", 0, 0, SeverityWarning},
	{RuleDiscoveryFindingPII, "alertRules.discoveryFindingPII", "alertRules.discoveryFindingPIIDesc", 0, 0, SeverityCritical},
	{RuleDiscoveryFindingDataProd, "alertRules.discoveryFindingDataProd", "alertRules.discoveryFindingDataProdDesc", 0, 0, SeverityInfo},
	{RuleLoginFailedBurst, "alertRules.loginFailedBurst", "alertRules.loginFailedBurstDesc", 10, 5, SeverityCritical},
	{RuleAPIKeyRotated, "alertRules.apiKeyRotated", "alertRules.apiKeyRotatedDesc", 0, 0, SeverityInfo},
	{RuleRbacDeniedDigest, "alertRules.rbacDeniedDigest", "alertRules.rbacDeniedDigestDesc", 30, 10, SeverityWarning},
	{RuleRbacUserRoles, "alertRules.rbacUserRoles", "alertRules.rbacUserRolesDesc", 0, 0, SeverityWarning},
	{RuleRbacRolePerms, "alertRules.rbacRolePerms", "alertRules.rbacRolePermsDesc", 0, 0, SeverityWarning},
	{RuleUserCreated, "alertRules.userCreated", "alertRules.userCreatedDesc", 0, 0, SeverityInfo},
	{RuleWebhookAuthBurst, "alertRules.webhookAuthBurst", "alertRules.webhookAuthBurstDesc", 10, 5, SeverityCritical},
	{RuleAgentRunFailed, "alertRules.agentRunFailed", "alertRules.agentRunFailedDesc", 0, 0, SeverityWarning},
	{RuleBackgroundJobFailed, "alertRules.backgroundJobFailed", "alertRules.backgroundJobFailedDesc", 0, 0, SeverityWarning},
	{RuleSandboxDeployFailed, "alertRules.sandboxDeployFailed", "alertRules.sandboxDeployFailedDesc", 0, 0, SeverityWarning},
	{RuleWebhookExhausted, "alertRules.webhookExhausted", "alertRules.webhookExhaustedDesc", 0, 0, SeverityWarning},
	{RuleDatasourceProbeFail, "alertRules.datasourceProbeFail", "alertRules.datasourceProbeFailDesc", 0, 0, SeverityWarning},
	{RuleEvalRunFailed, "alertRules.evalRunFailed", "alertRules.evalRunFailedDesc", 0, 0, SeverityWarning},
	{RuleAgentSpendCapHit, "alertRules.agentSpendCapHit", "alertRules.agentSpendCapHitDesc", 0, 0, SeverityWarning},
	{RuleAgentMaxRetriesHit, "alertRules.agentMaxRetriesHit", "alertRules.agentMaxRetriesHitDesc", 0, 0, SeverityWarning},
	{RuleConfigImportFailed, "alertRules.configImportFailed", "alertRules.configImportFailedDesc", 0, 0, SeverityWarning},
	{RuleConfigExportFailed, "alertRules.configExportFailed", "alertRules.configExportFailedDesc", 0, 0, SeverityWarning},
	{RuleAutoscalingScaled, "alertRules.autoscalingScaled", "alertRules.autoscalingScaledDesc", 0, 0, SeverityInfo},
	{RuleDLQSpike, "alertRules.dlqSpike", "alertRules.dlqSpikeDesc", 30, 5, SeverityWarning},
	{RuleJobsReaperReclaimed, "alertRules.jobsReaperReclaimed", "alertRules.jobsReaperReclaimedDesc", 0, 3, SeverityWarning},
	{RuleMCPInvokeErrorBurst, "alertRules.mcpInvokeErrorBurst", "alertRules.mcpInvokeErrorBurstDesc", 10, 10, SeverityWarning},
	{RuleDataQualityFailed, "alertRules.dataQualityFailed", "alertRules.dataQualityFailedDesc", 0, 0, SeverityWarning},
}

// validSeverity checks a severity string belongs to the allowed set.
func validSeverity(s string) bool {
	return s == SeverityInfo || s == SeverityWarning || s == SeverityCritical
}

// ClampSeverity normalizes any severity to the allowed set.
func ClampSeverity(s string) string {
	switch s {
	case SeverityInfo, SeverityCritical:
		return s
	}
	return SeverityWarning
}

// SeverityIndex orders severity for UI (info < warning < critical).
func SeverityIndex(s string) int {
	switch s {
	case SeverityInfo:
		return 0
	case SeverityWarning:
		return 1
	case SeverityCritical:
		return 2
	}
	return 1
}

// FindRuleDefault returns the catalog entry whose Kind matches, or nil when
// the kind is not a system rule. SystemRules is a static const so the pointer
// stays valid for the process lifetime.
func FindRuleDefault(kind string) *RuleDefault {
	for i := 0; i < len(SystemRules); i += 1 {
		if SystemRules[i].Kind == kind {
			return &SystemRules[i]
		}
	}
	return nil
}

// HasRule reports whether kind is a known system rule (used by the API to
// reject unknown kinds and by packs to skip bookkeeping).
func HasRule(kind string) bool {
	return FindRuleDefault(kind) != nil
}

// parseOverrides decodes alert_rules JSONB into a kind → override map.
func parseOverrides(raw []byte) map[string]RuleOverride {
	out := map[string]RuleOverride{}
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return out
	}
	var m map[string]RuleOverride
	if err := json.Unmarshal(raw, &m); err != nil {
		return out
	}
	for _, def := range SystemRules {
		if v, ok := m[def.Kind]; ok {
			out[def.Kind] = v
		}
	}
	return out
}

// ResolveRuleConfig merges stored alert_rules over the system default for one
// kind. Unknown kinds fall back to the default (callers must HasRule() first).
// System default: Enabled=false (opt-in packs; operators must turn rules on).
func ResolveRuleConfig(raw []byte, kind string, def *RuleDefault) RuleConfig {
	out := RuleConfig{
		Enabled:   false,
		WindowMin: def.WindowMin,
		Threshold: def.Threshold,
		Severity:  def.Severity,
	}
	overrides := parseOverrides(raw)
	if v, ok := overrides[kind]; ok {
		if v.Enabled != nil {
			out.Enabled = *v.Enabled
		}
		if v.WindowMin != nil && *v.WindowMin > 0 {
			out.WindowMin = *v.WindowMin
		}
		if v.Threshold != nil && *v.Threshold >= 1 {
			out.Threshold = *v.Threshold
		}
		if v.Severity != nil && validSeverity(*v.Severity) {
			out.Severity = *v.Severity
		}
	}
	return out
}

// RuleEnabled is a convenience for packs: is this rule on? Absent config →
// disabled (system default is opt-in).
func RuleEnabled(raw []byte, kind string) bool {
	def := FindRuleDefault(kind)
	if def == nil {
		return false
	}
	return ResolveRuleConfig(raw, kind, def).Enabled
}

// RuleParams returns window/threshold (in minutes) to use for burst/digest
// kinds, falling back to the system default when the override is absent.
func RuleParams(raw []byte, kind string) (int32, int32) {
	def := FindRuleDefault(kind)
	if def == nil {
		return 0, 0
	}
	cfg := ResolveRuleConfig(raw, kind, def)
	return cfg.WindowMin, cfg.Threshold
}

// NormalizeAlertRules validates + clamps a submitted alert_rules payload
// against the system catalog. Unknown keys are dropped. Returns JSONB.
func NormalizeAlertRules(raw json.RawMessage) ([]byte, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return []byte(`{}`), nil
	}
	var in map[string]RuleOverride
	if err := json.Unmarshal([]byte(s), &in); err != nil {
		return nil, err
	}
	out := map[string]any{}
	for _, def := range SystemRules {
		if v, ok := in[def.Kind]; ok {
			entry := map[string]any{}
			if v.Enabled != nil {
				entry["enabled"] = *v.Enabled
			}
			if v.WindowMin != nil {
				w := *v.WindowMin
				if w < 1 {
					w = 1
				}
				if w > WindowMinMax {
					w = WindowMinMax
				}
				entry["window_min"] = w
			}
			if v.Threshold != nil {
				th := *v.Threshold
				if th < 1 {
					th = 1
				}
				if th > ThresholdMax {
					th = ThresholdMax
				}
				entry["threshold"] = th
			}
			if v.Severity != nil {
				entry["severity"] = ClampSeverity(*v.Severity)
			}
			if len(entry) > 0 {
				out[def.Kind] = entry
			}
		}
	}
	b, _ := json.Marshal(out)
	return b, nil
}

// SeverityFromString resolves a severity name to the string constant.
func SeverityFromString(s string) string {
	switch strings.TrimSpace(strings.ToLower(s)) {
	case "info":
		return SeverityInfo
	case "warning", "warn":
		return SeverityWarning
	case "critical", "crit":
		return SeverityCritical
	}
	return SeverityWarning
}

// WindowDuration converts a window_min override to a time.Duration.
func WindowDuration(windowMin int32) time.Duration {
	if windowMin <= 0 {
		windowMin = 10
	}
	return time.Duration(windowMin) * time.Minute
}

// RawRulesJSON returns the stored overrides as a JSON object (kind → rule),
// used by the API GET to let the UI submit PATCH with the current values.
func RawRulesJSON(raw []byte) json.RawMessage {
	overrides := parseOverrides(raw)
	out := map[string]any{}
	for kind, v := range overrides {
		entry := map[string]any{}
		if v.Enabled != nil {
			entry["enabled"] = *v.Enabled
		}
		if v.WindowMin != nil && *v.WindowMin > 0 {
			entry["window_min"] = *v.WindowMin
		}
		if v.Threshold != nil && *v.Threshold >= 1 {
			entry["threshold"] = *v.Threshold
		}
		if v.Severity != nil && validSeverity(*v.Severity) {
			entry["severity"] = *v.Severity
		}
		out[kind] = entry
	}
	b, _ := json.Marshal(out)
	if b == nil {
		return json.RawMessage(`{}`)
	}
	return json.RawMessage(b)
}
