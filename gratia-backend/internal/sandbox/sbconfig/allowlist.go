// Package sbconfig holds sandbox runtime allowlist + sb_* mint (no agentrun deps).
package sbconfig

import (
	"encoding/json"
	"strings"
)

const DefaultMaxDepth = 2

// Allowlist is stored under sandboxes.config.runtime and sealed into the snapshot.
type Allowlist struct {
	Agents []string `json:"agents"`
	Tools  []string `json:"tools"`
	LLMs   []string `json:"llms"`
}

// ParseAllowlist reads config.runtime from sandbox config JSON.
func ParseAllowlist(configJSON []byte) Allowlist {
	var root struct {
		Runtime Allowlist `json:"runtime"`
	}
	if len(configJSON) == 0 {
		return Allowlist{}
	}
	_ = json.Unmarshal(configJSON, &root)
	return normalizeAllowlist(root.Runtime)
}

func normalizeAllowlist(a Allowlist) Allowlist {
	return Allowlist{
		Agents: normalizeNames(a.Agents),
		Tools:  normalizeNames(a.Tools),
		LLMs:   normalizeNames(a.LLMs),
	}
}

func normalizeNames(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]struct{}{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, s)
	}
	return out
}

// Empty reports helpers should be off (fail-closed).
func (a Allowlist) Empty() bool {
	return len(a.Agents) == 0 && len(a.Tools) == 0 && len(a.LLMs) == 0
}

func (a Allowlist) allows(list []string, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, item := range list {
		if strings.EqualFold(item, name) {
			return true
		}
	}
	return false
}

func (a Allowlist) AllowsAgent(name string) bool { return a.allows(a.Agents, name) }
func (a Allowlist) AllowsTool(name string) bool  { return a.allows(a.Tools, name) }
func (a Allowlist) AllowsLLM(name string) bool   { return a.allows(a.LLMs, name) }

// MergeIntoConfig writes allowlist under config.runtime without dropping other keys.
func MergeIntoConfig(configJSON []byte, a Allowlist) ([]byte, error) {
	var root map[string]any
	if len(configJSON) == 0 {
		root = map[string]any{}
	} else if err := json.Unmarshal(configJSON, &root); err != nil {
		return nil, err
	}
	root["runtime"] = normalizeAllowlist(a)
	return json.Marshal(root)
}
