package llmutil

import (
	"encoding/json"
	"strings"
)

const (
	TypeEmbedding = "embeddings"
	TypeDecisions = "decisions"
	PoolProvider  = "gratia"
)

// TypeFromExtra reads gm.type from gratia.llms.extra JSON.
// Legacy rows may still carry the old "sofia" envelope; it is honored
// as a fallback while "gm" takes precedence.
func TypeFromExtra(extra []byte) string {
	if len(extra) == 0 {
		return "llm"
	}
	var root map[string]interface{}
	if err := json.Unmarshal(extra, &root); err != nil {
		return "llm"
	}
	if env := extraEnvelope(root); env != nil {
		t, _ := env["type"].(string)
		return NormalizeType(t)
	}
	return "llm"
}

// extraEnvelope returns the internal metadata envelope from an extra JSON
// object. Prefers the current "gm" key; falls back to the legacy "sofia"
// key (pre-rename data) when "gm" is absent.
func extraEnvelope(root map[string]interface{}) map[string]interface{} {
	if env, ok := root["gm"].(map[string]interface{}); ok && env != nil {
		return env
	}
	env, _ := root["sofia"].(map[string]interface{})
	return env
}

// NormalizeType maps client values to llm | embeddings | decisions.
func NormalizeType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case TypeEmbedding, "embed", "embedding":
		return TypeEmbedding
	case TypeDecisions, "decision", "system1", "system_one":
		return TypeDecisions
	default:
		return "llm"
	}
}

// IsEmbedding reports whether the LLM row is an embedding model.
func IsEmbedding(extra []byte) bool {
	return TypeFromExtra(extra) == TypeEmbedding
}

// IsDecisions reports whether the LLM row is a System-1 decision model
// (OpenRouter Decisions / Jev-compatible), not chat or embeddings.
func IsDecisions(extra []byte) bool {
	return TypeFromExtra(extra) == TypeDecisions
}

// IsPoolProvider reports whether provider is the reserved virtual pool provider.
func IsPoolProvider(provider string) bool {
	return strings.EqualFold(strings.TrimSpace(provider), PoolProvider)
}

// IsPool reports whether an LLM row represents a virtual Model Pool.
func IsPool(provider string, extra []byte) bool {
	if IsPoolProvider(provider) {
		return true
	}
	if len(extra) == 0 {
		return false
	}
	var root map[string]interface{}
	if err := json.Unmarshal(extra, &root); err != nil {
		return false
	}
	env := extraEnvelope(root)
	if env == nil {
		return false
	}
	_, hasRoute := env["route"].(map[string]interface{})
	return hasRoute
}

// CapabilitiesFromExtra returns declared gm.capabilities on a real model.
func CapabilitiesFromExtra(extra []byte) map[string]bool {
	if len(extra) == 0 {
		return nil
	}
	var root map[string]interface{}
	if err := json.Unmarshal(extra, &root); err != nil {
		return nil
	}
	env := extraEnvelope(root)
	if env == nil {
		return nil
	}
	raw, ok := env["capabilities"].(map[string]interface{})
	if !ok || len(raw) == 0 {
		return nil
	}
	out := make(map[string]bool, len(raw))
	for k, v := range raw {
		if b, ok := v.(bool); ok {
			out[strings.ToLower(strings.TrimSpace(k))] = b
		}
	}
	return out
}

// RegionFromExtra returns declared gm.region on a real model (lowercased).
func RegionFromExtra(extra []byte) string {
	if len(extra) == 0 {
		return ""
	}
	var root map[string]interface{}
	if err := json.Unmarshal(extra, &root); err != nil {
		return ""
	}
	env := extraEnvelope(root)
	if env == nil {
		return ""
	}
	r, _ := env["region"].(string)
	return strings.ToLower(strings.TrimSpace(r))
}
