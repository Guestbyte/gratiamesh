package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
)

// ResolveTargetLLM builds a Bifrost chat model for target_kind=llm suites.
// Completions only: no tools, no RAG, no agent graph.
func ResolveTargetLLM(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite) (*llmgateway.BifrostChatModel, db.GratiaLLM, TargetOverridesSpec, error) {
	if q == nil {
		return nil, db.GratiaLLM{}, TargetOverridesSpec{}, fmt.Errorf("nil queries")
	}
	if !suite.TargetLLMID.Valid {
		return nil, db.GratiaLLM{}, TargetOverridesSpec{}, fmt.Errorf("suite missing target_llm_id")
	}
	llmID := suite.TargetLLMID.UUID
	spec := ParseTargetOverrides(suite.TargetOverrides)
	if spec.LLMID != "" {
		id, err := uuid.Parse(spec.LLMID)
		if err != nil {
			return nil, db.GratiaLLM{}, spec, fmt.Errorf("target_overrides.llm_id invalid: %w", err)
		}
		llmID = id
	}
	llm, err := q.GetLLMByID(ctx, llmID)
	if err != nil {
		return nil, db.GratiaLLM{}, spec, fmt.Errorf("get target llm: %w", err)
	}
	if !llm.Enabled {
		return nil, llm, spec, fmt.Errorf("target llm disabled")
	}
	mid := llmgateway.BifrostModelID(llm.Provider, llmgateway.EffectiveModelName(llm.ModelName, llm.Name))
	if mid == "" {
		return nil, llm, spec, fmt.Errorf("target llm has empty model id")
	}
	model := llmgateway.NewBifrostChatModel(llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase()), mid)
	temp := 0.0
	if llm.Temperature.Valid {
		temp = llm.Temperature.Float64
	}
	if spec.Temperature != nil {
		temp = *spec.Temperature
	}
	model = model.WithTemperature(temp)
	effort := ""
	if llm.ReasoningEffort.Valid {
		effort = strings.TrimSpace(llm.ReasoningEffort.String)
	}
	if spec.ReasoningEffort != nil {
		effort = strings.TrimSpace(*spec.ReasoningEffort)
	}
	if effort != "" {
		model = model.WithReasoning(effort)
	}
	return model, llm, spec, nil
}

// BuildLLMTargetSnapshot captures LLM identity for the run row.
func BuildLLMTargetSnapshot(llm db.GratiaLLM, overrides TargetOverridesSpec) []byte {
	snap := map[string]any{
		"target_kind": TargetKindLLM,
		"llm_id":      llm.ID.String(),
		"llm_name":    llm.Name,
		"provider":    llm.Provider,
		"model_name":  llm.ModelName,
	}
	if overrides.SystemPrompt != nil {
		snap["system_prompt"] = *overrides.SystemPrompt
	}
	if overrides.Temperature != nil {
		snap["temperature"] = *overrides.Temperature
	}
	if overrides.ReasoningEffort != nil {
		snap["reasoning_effort"] = *overrides.ReasoningEffort
	}
	b, _ := json.Marshal(snap)
	return b
}

// EffectiveSystemPrompt returns override prompt or empty (caller may skip system message).
func EffectiveSystemPrompt(overrides TargetOverridesSpec) string {
	if overrides.SystemPrompt == nil {
		return ""
	}
	return strings.TrimSpace(*overrides.SystemPrompt)
}
