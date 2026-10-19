package guardrails

import (
	"encoding/json"
	"strings"
)

// Risk tiers for tool calls. Dangerous always needs approval when the agent
// opts in; mutating is configurable. Read never pauses.
const (
	RiskRead      = "read"
	RiskMutating  = "mutating"
	RiskDangerous = "dangerous"
)

// ToolHITL is the per-agent pause policy. Both flags default false so
// existing agents do not block unattended runs (including gratia-assistant).
type ToolHITL struct {
	Mutating  bool `json:"mutating"`
	Dangerous bool `json:"dangerous"`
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
		tt == "http",
		tt == "api":
		return RiskMutating
	default:
		return RiskRead
	}
}

// RequiresHITL reports whether this tier must pause under the agent policy.
func RequiresHITL(tier string, policy ToolHITL) bool {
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
