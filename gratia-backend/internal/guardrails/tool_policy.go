package guardrails

import (
	"encoding/json"
	"strings"
)

// ToolPolicy is the per-agent allow/deny list of tool names.
// Empty Allow means no allowlist (all bound tools stay). Deny always removes.
type ToolPolicy struct {
	Allow []string `json:"allow,omitempty"`
	Deny  []string `json:"deny,omitempty"`
}

// ParseToolPolicy reads agents.tool_policy. Empty or invalid JSON is opt-out.
func ParseToolPolicy(raw []byte) ToolPolicy {
	if len(raw) == 0 {
		return ToolPolicy{}
	}
	var p ToolPolicy
	if err := json.Unmarshal(raw, &p); err != nil {
		return ToolPolicy{}
	}
	return NormalizeToolPolicy(p)
}

// NormalizeToolPolicy trims names and drops empties.
func NormalizeToolPolicy(p ToolPolicy) ToolPolicy {
	return ToolPolicy{
		Allow: normalizeToolNames(p.Allow),
		Deny:  normalizeToolNames(p.Deny),
	}
}

// MarshalToolPolicy encodes a policy for storage.
func MarshalToolPolicy(p ToolPolicy) []byte {
	p = NormalizeToolPolicy(p)
	b, err := json.Marshal(p)
	if err != nil {
		return []byte(`{}`)
	}
	if len(p.Allow) == 0 && len(p.Deny) == 0 {
		return []byte(`{}`)
	}
	return b
}

// ToolAllowed reports whether a tool name may run under the policy.
func ToolAllowed(name string, p ToolPolicy) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	for _, d := range p.Deny {
		if d == n {
			return false
		}
	}
	if len(p.Allow) == 0 {
		return true
	}
	for _, a := range p.Allow {
		if a == n {
			return true
		}
	}
	return false
}

// FilterToolNames keeps names allowed by the policy (order preserved).
func FilterToolNames(names []string, p ToolPolicy) []string {
	if len(names) == 0 {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if ToolAllowed(name, p) {
			out = append(out, name)
		}
	}
	return out
}

func normalizeToolNames(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		n := strings.ToLower(strings.TrimSpace(raw))
		if n == "" {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	return out
}
