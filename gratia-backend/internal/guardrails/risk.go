package guardrails

import (
	"encoding/json"
	"strings"
	"time"
)

// Risk tiers for tool calls. Dangerous always needs approval when the agent
// opts in; mutating is configurable. Read never pauses unless named in tools[].
const (
	RiskRead      = "read"
	RiskMutating  = "mutating"
	RiskDangerous = "dangerous"
)

const (
	ApproverSponsor     = "sponsor"
	ApproverNamed       = "named"
	ApproverAnyWithPerm = "any_with_perm"
	DefaultApproverPerm = "hitl.decide"
	DefaultHITLTTLHours = 24
	MaxHITLTTLHours     = 168 // 7d
)

// ToolHITL is the per-agent pause policy. Flags default false so existing
// agents do not block unattended runs (including gratia-assistant).
type ToolHITL struct {
	Mutating        bool     `json:"mutating"`
	Dangerous       bool     `json:"dangerous"`
	Tools           []string `json:"tools,omitempty"`
	TTLHours        int      `json:"ttl_hours,omitempty"`
	ApproverPolicy  string   `json:"approver_policy,omitempty"`
	ApproverUserIDs []string `json:"approver_user_ids,omitempty"`
	ApproverPerm    string   `json:"approver_perm,omitempty"`
	WebhookURL      string   `json:"webhook_url,omitempty"`
	WebhookSecret   string   `json:"webhook_secret,omitempty"`
}

// ParseToolHITL reads agents.tool_hitl. Empty or invalid JSON is opt-out.
func ParseToolHITL(raw []byte) ToolHITL {
	if len(raw) == 0 {
		return ToolHITL{}
	}
	var p ToolHITL
	if err := json.Unmarshal(raw, &p); err != nil {
		return ToolHITL{}
	}
	return p
}

// MarshalToolHITL encodes a policy for storage.
func MarshalToolHITL(p ToolHITL) []byte {
	b, err := json.Marshal(p)
	if err != nil {
		return []byte(`{"mutating":false,"dangerous":false}`)
	}
	return b
}

// HITLEnabled reports whether any HITL path can fire for this agent.
func HITLEnabled(raw []byte) bool {
	p := ParseToolHITL(raw)
	return p.Mutating || p.Dangerous || len(p.Tools) > 0
}

// EffectiveTTL returns the park TTL clamped to [1h, 7d].
func (p ToolHITL) EffectiveTTL() time.Duration {
	h := p.TTLHours
	if h <= 0 {
		h = DefaultHITLTTLHours
	}
	if h > MaxHITLTTLHours {
		h = MaxHITLTTLHours
	}
	return time.Duration(h) * time.Hour
}

// EffectiveApproverPolicy normalizes approver_policy.
func (p ToolHITL) EffectiveApproverPolicy() string {
	switch strings.ToLower(strings.TrimSpace(p.ApproverPolicy)) {
	case ApproverNamed:
		return ApproverNamed
	case ApproverAnyWithPerm:
		return ApproverAnyWithPerm
	default:
		return ApproverSponsor
	}
}

// EffectiveApproverPerm is the RBAC floor for Decide.
func (p ToolHITL) EffectiveApproverPerm() string {
	if s := strings.TrimSpace(p.ApproverPerm); s != "" {
		return s
	}
	return DefaultApproverPerm
}

// ClassifyTool maps a tool name and type to a risk tier.
// Writes and deletes are dangerous; creates/updates and HTTP tools are mutating.
func ClassifyTool(name, toolType string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	tt := strings.ToLower(strings.TrimSpace(toolType))
	switch {
	case strings.Contains(n, "delete"),
		strings.Contains(n, "destroy"),
		strings.Contains(n, "drop"),
		strings.HasPrefix(n, "gm_delete"),
		strings.Contains(n, "deploy"),
		strings.Contains(n, "evaluatejs"),
		strings.Contains(n, "exec"):
		return RiskDangerous
	case strings.HasPrefix(n, "gm_create"),
		strings.HasPrefix(n, "gm_update"),
		strings.HasPrefix(n, "gm_set"),
		strings.HasPrefix(n, "gm_bind"),
		strings.HasPrefix(n, "gm_publish"),
		strings.Contains(n, "write"),
		strings.Contains(n, "insert"),
		strings.Contains(n, "update"),
		strings.Contains(n, "upsert"),
		n == "create_data_product",
		n == "extend_data_product",
		n == "alter_data_product_column",
		tt == "http",
		tt == "api":
		return RiskMutating
	default:
		return RiskRead
	}
}

// MandatoryHITL reports whether a tool call must always park for explicit user
// confirmation regardless of the agent's tool_hitl policy.
func MandatoryHITL(toolName string) bool {
	switch strings.ToLower(strings.TrimSpace(toolName)) {
	case "create_data_product", "delete_data_product_column", "delete_record":
		return true
	default:
		return false
	}
}

// RequiresHITL reports whether this tool call must park under the agent policy.
// Allowlist tools[] always parks; otherwise risk-tier flags apply.
func RequiresHITL(toolName, tier string, policy ToolHITL) bool {
	n := strings.TrimSpace(toolName)
	for _, listed := range policy.Tools {
		if strings.EqualFold(strings.TrimSpace(listed), n) {
			return true
		}
	}
	if tier == "" {
		tier = ClassifyTool(toolName, "")
	}
	switch tier {
	case RiskDangerous:
		return policy.Dangerous
	case RiskMutating:
		return policy.Mutating
	default:
		return false
	}
}

// NormalizePIIPolicy accepts allow or deny. Anything else is allow.
func NormalizePIIPolicy(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "deny") {
		return "deny"
	}
	return "allow"
}

// NormalizeDataClassification restricts knowledge labels to the migration check.
func NormalizeDataClassification(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "public", "internal", "confidential", "restricted":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "unclassified"
	}
}
