package eval

// JudgeCatalogEntry describes a built-in judge for UI/API discovery.
type JudgeCatalogEntry struct {
	Kind        string         `json:"kind"`
	Label       string         `json:"label"`
	Description string         `json:"description"`
	NeedsLLM    bool           `json:"needs_llm"`
	ConfigKeys  []string       `json:"config_keys,omitempty"`
	Example     map[string]any `json:"example,omitempty"`
}

// JudgeCatalog returns the extensible judge catalog (MVP kinds + custom LLM rubric).
func JudgeCatalog() []JudgeCatalogEntry {
	return []JudgeCatalogEntry{
		{
			Kind:        JudgeExactMatch,
			Label:       "Exact match",
			Description: "Normalized equality of response vs expected_answer.",
			NeedsLLM:    false,
		},
		{
			Kind:        JudgeContains,
			Label:       "Contains",
			Description: "Response must contain expected_answer (case-insensitive).",
			NeedsLLM:    false,
		},
		{
			Kind:        JudgeSimilarity,
			Label:       "Similarity",
			Description: "Lexical Dice similarity ≥ 0.5 vs expected_answer.",
			NeedsLLM:    false,
		},
		{
			Kind:        JudgeLLMRelevance,
			Label:       "LLM relevance",
			Description: "LLM scores 1–5 how relevant the RESPONSE is to the QUERY (no expected_answer required).",
			NeedsLLM:    true,
			ConfigKeys:  []string{"system_prompt"},
			Example: map[string]any{
				"kind": JudgeLLMRelevance,
				"name": "relevance",
			},
		},
		{
			Kind:        JudgeLLMAdherence,
			Label:       "LLM adherence",
			Description: "LLM scores 1–5 how well the response fulfills expected_behavior. Optional config.system_prompt overrides the default rubric.",
			NeedsLLM:    true,
			ConfigKeys:  []string{"system_prompt"},
			Example: map[string]any{
				"kind":    JudgeLLMAdherence,
				"primary": true,
				"config":  map[string]any{"system_prompt": "Score adherence 1-5 as JSON {\"score\":n,\"reason\":\"…\"}."},
			},
		},
		{
			Kind:        JudgeLLMCustom,
			Label:       "LLM custom rubric",
			Description: "Same 1–5 JSON scoring as adherence, but requires config.system_prompt (your custom judge instructions).",
			NeedsLLM:    true,
			ConfigKeys:  []string{"system_prompt"},
			Example: map[string]any{
				"kind": JudgeLLMCustom,
				"name": "cites_policy",
				"config": map[string]any{
					"system_prompt": "Score 1-5 whether RESPONSE cites Acme vacation policy. Return JSON {\"score\":n,\"reason\":\"…\"}.",
				},
			},
		},
	}
}
