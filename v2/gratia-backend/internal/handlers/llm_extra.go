package handlers

import (
	"encoding/json"

	"gratia/internal/llmutil"
)

const (
	llmTypeChat      = "llm"
	llmTypeEmbedding = llmutil.TypeEmbedding
)

func normalizeLLMType(t string) string {
	return llmutil.NormalizeType(t)
}

func llmTypeFromExtraJSON(extra []byte) string {
	return llmutil.TypeFromExtra(extra)
}

func buildLLMExtraJSON(req LLMRequest, existing []byte) ([]byte, error) {
	root := map[string]interface{}{}
	if len(existing) > 0 {
		_ = json.Unmarshal(existing, &root)
	}
	if req.Extra != nil {
		for k, v := range req.Extra {
			root[k] = v
		}
	}
	typ := normalizeLLMType(req.Type)
	if typ == llmTypeChat && req.Type == "" {
		typ = llmTypeFromExtraJSON(existing)
	}
	sofia, _ := root["sofia"].(map[string]interface{})
	if sofia == nil {
		sofia = map[string]interface{}{}
	}
	sofia["type"] = typ
	root["sofia"] = sofia
	return json.Marshal(root)
}
