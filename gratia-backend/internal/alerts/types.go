package alerts

import (
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
)

// Kind identifiers (PLAN_ALERTS MVP + packs).
const (
	KindEvalThresholdFailed = "eval.run.threshold_failed"
	KindEvalRegression      = "eval.run.regression"
	KindQuotaWarning        = "usage.quota.warning"
	KindChannelTest         = "alert.channel.test"

	// Fase 4 — Pack Knowledge.
	KindKnowledgeReindexFailed   = "knowledge.reindex.failed"
	KindKnowledgeDegraded        = "knowledge.degraded"
	KindKnowledgeError           = "knowledge.error"
	KindKnowledgeTikaDown        = "knowledge.ingest.tika_down"
	KindKnowledgeGraphMutFail    = "knowledge.graph.mutation.failed"
	KindDiscoveryFindingPII      = "discovery.finding.pii"
	KindDiscoveryFindingDataProd = "discovery.finding.data_product"

	// Fase 5 — Pack Security.
	KindLoginFailed      = "auth.login.failed" // internal counter (no mail)
	KindLoginFailedBurst = "auth.login.failed_burst"
	KindRbacDenied       = "auth.rbac.denied" // internal counter (no mail)
	KindRbacDeniedDigest = "rbac.denied_digest"
	KindAPIKeyRotated    = "user.api_key.rotated"
	KindRbacUserRoles    = "rbac.user.roles_changed"
	KindRbacRolePerms    = "rbac.role.permissions_changed"
	KindUserCreated      = "user.created"
	KindWebhookAuthFail  = "webhook.inbound.auth_failed" // internal counter
	KindWebhookAuthBurst = "webhook.inbound.auth_burst"

	// Fase 6 — Pack Reliability.
	KindAgentRunFailed      = "agent_run.failed"
	KindBackgroundJobFailed = "background_job.failed"
	KindSandboxDeployFailed = "sandbox.deploy.failed"
	KindWebhookExhausted    = "webhook.outbound.exhausted"
	KindDatasourceProbeFail = "datasource.probe.failed"
	KindEvalRunFailed       = "eval.run.failed"
	KindAgentSpendCapHit    = "agent.spend_cap.hit"
	KindAgentMaxRetriesHit  = "agent.max_retries.hit"
	KindConfigImportFailed  = "config.import.failed"
	KindConfigExportFailed  = "config.export.failed"
	KindAutoscalingScaled   = "autoscaling.scaled"
	KindDLQFailed           = "dlq.job.failed" // internal counter for spike
	KindDLQSpike            = "dlq.spike"
	KindJobsReaperReclaimed = "jobs.reaper.reclaimed"
	KindMCPInvokeError      = "mcp.invoke.error" // internal counter
	KindMCPInvokeErrorBurst = "mcp.invoke.error_burst"

	// Fase 7 — Pack Data Quality (PLAN_DATA_CONTRACTS.md I4).
	KindDataQualityFailed = "data_quality.failed"
)

const (
	StatusPending = "pending"
	StatusSent    = "sent"
	StatusSkipped = "skipped"
	StatusFailed  = "failed"

	ChannelSMTP = "smtp"

	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"

	SkipNoSMTP       = "no_smtp"
	SkipNoRecipients = "no_recipients"
	SkipDeduped      = "deduped"
)

// Recipients is the hybrid D8 model: RBAC role names and/or explicit emails.
type Recipients struct {
	Roles  []string `json:"roles,omitempty"`
	Emails []string `json:"emails,omitempty"`
}

// NotifySpec is eval_suites.notify JSON.
type NotifySpec struct {
	Enabled      bool     `json:"enabled"`
	OnThreshold  bool     `json:"on_threshold"`
	OnRegression bool     `json:"on_regression"`
	ScheduleOnly bool     `json:"schedule_only"`
	Roles        []string `json:"roles,omitempty"`
	Emails       []string `json:"emails,omitempty"`
}

// DefaultNotifySpec returns notify-off defaults (empty = no mail until configured).
func DefaultNotifySpec() NotifySpec {
	return NotifySpec{
		Enabled:      false,
		OnThreshold:  true,
		OnRegression: true,
		ScheduleOnly: false,
		Roles:        []string{"admin"},
		Emails:       nil,
	}
}

// NormalizeNotifySpec clamps notify JSON.
func NormalizeNotifySpec(n NotifySpec) NotifySpec {
	out := n
	out.Roles = normalizeRoleList(out.Roles)
	out.Emails = normalizeEmailList(out.Emails)
	if len(out.Roles) == 0 && len(out.Emails) == 0 && out.Enabled {
		out.Roles = []string{"admin"}
	}
	return out
}

// ParseNotifySpec decodes suite notify JSONB.
func ParseNotifySpec(raw []byte) NotifySpec {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return DefaultNotifySpec()
	}
	var n NotifySpec
	if err := json.Unmarshal(raw, &n); err != nil {
		return DefaultNotifySpec()
	}
	return NormalizeNotifySpec(n)
}

// MarshalNotifySpec encodes notify for JSONB.
func MarshalNotifySpec(n NotifySpec) ([]byte, error) {
	return json.Marshal(NormalizeNotifySpec(n))
}

// RecipientsFromNotify builds hybrid recipients from suite notify.
func RecipientsFromNotify(n NotifySpec) Recipients {
	return Recipients{Roles: n.Roles, Emails: n.Emails}
}

// NormalizeRecipients cleans roles/emails.
func NormalizeRecipients(r Recipients) Recipients {
	return Recipients{
		Roles:  normalizeRoleList(r.Roles),
		Emails: normalizeEmailList(r.Emails),
	}
}

// ParseRecipients decodes alert_default_recipients JSONB.
func ParseRecipients(raw []byte) Recipients {
	if len(raw) == 0 || string(raw) == "null" {
		return Recipients{Roles: []string{"admin"}}
	}
	var r Recipients
	if err := json.Unmarshal(raw, &r); err != nil {
		return Recipients{Roles: []string{"admin"}}
	}
	out := NormalizeRecipients(r)
	if len(out.Roles) == 0 && len(out.Emails) == 0 {
		out.Roles = []string{"admin"}
	}
	return out
}

func normalizeRoleList(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, r := range in {
		r = strings.TrimSpace(strings.ToLower(r))
		if r == "" {
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		out = append(out, r)
	}
	return out
}

func normalizeEmailList(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, e := range in {
		e = strings.TrimSpace(strings.ToLower(e))
		if e == "" {
			continue
		}
		if _, err := mail.ParseAddress(e); err != nil {
			continue
		}
		if _, ok := seen[e]; ok {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	return out
}

// SMTPConfigured reports whether host+from are set (password optional for open relays).
func SMTPConfigured(host, from string) bool {
	return strings.TrimSpace(host) != "" && strings.TrimSpace(from) != ""
}

// ClampWarnPercent keeps warn % in (0, 100).
func ClampWarnPercent(p int32) int32 {
	if p <= 0 {
		return 80
	}
	if p >= 100 {
		return 99
	}
	return p
}

// ShouldWarnQuota is true when projected usage is in [warn%, limit).
func ShouldWarnQuota(used, reserved, limit int64, warnPercent int32) bool {
	if limit <= 0 {
		return false
	}
	wp := ClampWarnPercent(warnPercent)
	projected := used + reserved
	if projected < 0 {
		projected = 0
	}
	if projected >= limit {
		return false // hard path — no soft-warn mail (D9)
	}
	thresh := (limit * int64(wp)) / 100
	if thresh <= 0 {
		thresh = 1
	}
	return projected >= thresh
}

// FormatQuotaWarnMessage builds a human message for soft-warn email.
func FormatQuotaWarnMessage(subject string, used, reserved, limit int64, warnPercent int32, period string) string {
	projected := used + reserved
	pct := 0.0
	if limit > 0 {
		pct = float64(projected) * 100 / float64(limit)
	}
	return fmt.Sprintf(
		"Token quota soft-warn for %s: %d / %d (%.0f%%, warn at %d%%, period=%s).",
		subject, projected, limit, pct, ClampWarnPercent(warnPercent), period,
	)
}
