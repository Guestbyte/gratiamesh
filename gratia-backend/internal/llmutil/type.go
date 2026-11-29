package llmutil

import (
	"encoding/json"
	"strings"
)

const (
	TypeEmbedding = "embeddings"
	TypeDecisions = "decisions"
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
