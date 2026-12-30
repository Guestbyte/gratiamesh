package handlers

import (
	"encoding/json"

	"gratia/internal/llmutil"
)

const (
	llmTypeChat      = "llm"
	llmTypeEmbedding = llmutil.TypeEmbedding
	llmTypeDecisions = llmutil.TypeDecisions

	// extraEnvelopeKey is the internal metadata envelope inside
	// gratia.llms.extra. Rows created before the rename may still carry
	// the legacy "sofia" key; it is migrated to "gm" on write.
	extraEnvelopeKey       = "gm"
	extraEnvelopeKeyLegacy = "sofia"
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
	// Migrate the legacy "sofia" envelope to "gm" and drop the old key.
	env, _ := root[extraEnvelopeKey].(map[string]interface{})
	if env == nil {
		env, _ = root[extraEnvelopeKeyLegacy].(map[string]interface{})
		delete(root, extraEnvelopeKeyLegacy)
	}
	if env == nil {
		env = map[string]interface{}{}
	}
	env["type"] = typ
	if req.Region != nil {
		if nr := llmutil.NormalizeRegion(*req.Region); nr != "" {
			env["region"] = nr
		} else {
			delete(env, "region")
		}
	}
	if req.ZDR != nil {
		env["zdr"] = *req.ZDR
	}
	if req.NoTraining != nil {
		env["no_training"] = *req.NoTraining
	}
	if req.MaskPII != nil {
		env["mask_pii"] = *req.MaskPII
	}
	root[extraEnvelopeKey] = env
	return json.Marshal(root)
}
