package llmcatalog

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmutil"

	"github.com/google/uuid"
)

// AnalysisResult is structured guidance for a registered Gratia LLM.
type AnalysisResult struct {
	LLM                      map[string]interface{} `json:"llm"`
	SuggestedUseCases        []string               `json:"suggested_use_cases"`
	SuggestedCategories      []string               `json:"suggested_categories"`
	SuggestedReasoningEffort string                 `json:"suggested_reasoning_effort"`
	SuggestedAgents          []string               `json:"suggested_agents,omitempty"`
	Warnings                 []string               `json:"warnings,omitempty"`
	Recommendation           string                 `json:"recommendation,omitempty"`
	Confidence               string                 `json:"confidence"`
	Sources                  []string               `json:"sources"`
	AgentCount               int64                  `json:"agent_count"`
	KnowledgeCount           int64                  `json:"knowledge_count"`
}

// AnalyzeRegisteredLLM builds use-case suggestions for a gratia.llms row.
func AnalyzeRegisteredLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (AnalysisResult, error) {
	provider := strings.TrimSpace(llm.Provider)
	modelName := strings.TrimSpace(llm.ModelName)
	llmType := llmutil.TypeFromExtra(llm.Extra)

	res := AnalysisResult{
		LLM: map[string]interface{}{
			"id":        llm.ID.String(),
			"name":      llm.Name,
			"provider":  provider,
			"modelName": modelName,
			"type":      llmType,
			"enabled":   llm.Enabled,
		},
		Sources: []string{},
	}

	llmRef := uuid.NullUUID{UUID: llm.ID, Valid: true}
	agentCount, err := q.CountAgentsUsingLLM(ctx, llmRef)
	if err != nil {
		return res, fmt.Errorf("count agents: %w", err)
	}
	knowledgeCount, err := q.CountKnowledgeUsingLLM(ctx, llmRef)
	if err != nil {
		return res, fmt.Errorf("count knowledge: %w", err)
	}
	res.AgentCount = agentCount
	res.KnowledgeCount = knowledgeCount

	if overlay, ok := LookupOverlay(provider, modelName); ok {
		res.SuggestedUseCases = append([]string(nil), overlay.UseCases...)
		res.SuggestedCategories = append([]string(nil), overlay.Categories...)
		res.SuggestedReasoningEffort = overlay.SuggestedReasoningEffort
		res.Recommendation = overlay.Recommendation
		res.Warnings = append([]string(nil), overlay.Warnings...)
		res.Sources = append(res.Sources, "model_catalog_overlay")
		res.Confidence = "high"
	}

	if llmType == "embeddings" {
		res.SuggestedCategories = appendUnique(res.SuggestedCategories, "embeddings", "rag")
		res.SuggestedUseCases = appendUnique(res.SuggestedUseCases, "Embeddings RAG")
		res.Sources = append(res.Sources, "llm_type")
		if res.Confidence == "" {
			res.Confidence = "medium"
		}
	}

	if res.SuggestedReasoningEffort == "" {
		res.SuggestedReasoningEffort = "low"
	}
	if res.Confidence == "" {
		res.Confidence = "low"
		res.Sources = append(res.Sources, "heuristic_default")
	}

	res.SuggestedAgents = suggestAgents(res.SuggestedCategories, llmType)
	return res, nil
}

func suggestAgents(categories []string, llmType string) []string {
	if llmType == "embeddings" {
		return nil
	}
	set := map[string]struct{}{}
	for _, c := range categories {
		switch c {
		case "platform-assistant":
			set["gratia-assistant"] = struct{}{}
		case "supervisor", "tool-calling":
			set["support-supervisor"] = struct{}{}
			set["poc-echo"] = struct{}{}
		case "code":
			set["code-assistant"] = struct{}{}
		case "chat-fast", "rag":
			set["chat-assistant"] = struct{}{}
			set["support-rag"] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}

func appendUnique(dst []string, vals ...string) []string {
	seen := map[string]struct{}{}
	for _, v := range dst {
		seen[strings.ToLower(v)] = struct{}{}
	}
	for _, v := range vals {
		k := strings.ToLower(v)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		dst = append(dst, v)
	}
	return dst
}
