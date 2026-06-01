package llmutil

import (
	"encoding/json"
	"strings"
)

const TypeEmbedding = "embeddings"

// TypeFromExtra reads sofia.type from gratia.llms.extra JSON.
func TypeFromExtra(extra []byte) string {
	if len(extra) == 0 {
		return "llm"
	}
	var root map[string]interface{}
	if err := json.Unmarshal(extra, &root); err != nil {
		return "llm"
	}
	sofia, _ := root["sofia"].(map[string]interface{})
	if sofia == nil {
		return "llm"
	}
	t, _ := sofia["type"].(string)
	return NormalizeType(t)
}

// NormalizeType maps client values to llm | embeddings.
func NormalizeType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case TypeEmbedding, "embed", "embedding":
		return TypeEmbedding
	default:
		return "llm"
	}
}

// IsEmbedding reports whether the LLM row is an embedding model.
func IsEmbedding(extra []byte) bool {
	return TypeFromExtra(extra) == TypeEmbedding
}
