package eval

import (
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// TargetOverridesSpec is the JSON shape of eval_suites.target_overrides.
type TargetOverridesSpec struct {
	LLMID           string   `json:"llm_id"`
	SystemPrompt    *string  `json:"system_prompt"`
	Temperature     *float64 `json:"temperature"`
	ReasoningEffort *string  `json:"reasoning_effort"`
}

// ParseTargetOverrides unmarshals suite target_overrides JSON.
func ParseTargetOverrides(raw []byte) TargetOverridesSpec {
	var spec TargetOverridesSpec
	if len(raw) == 0 {
		return spec
	}
	_ = json.Unmarshal(raw, &spec)
	spec.LLMID = strings.TrimSpace(spec.LLMID)
	return spec
}

// ApplyTargetOverrides returns a copy of agent with suite overrides applied
// (LLM / prompt / temperature / reasoning). Does not mutate the DB row.
func ApplyTargetOverrides(agent db.GratiaAgent, raw []byte) (db.GratiaAgent, error) {
	spec := ParseTargetOverrides(raw)
	out := agent
	if spec.LLMID != "" {
		id, err := uuid.Parse(spec.LLMID)
		if err != nil {
			return agent, fmt.Errorf("target_overrides.llm_id invalid: %w", err)
		}
		out.LLMID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if spec.SystemPrompt != nil {
		out.SystemPrompt = pgtype.Text{String: *spec.SystemPrompt, Valid: true}
	}
	if spec.Temperature != nil {
		out.Temperature = pgtype.Float8{Float64: *spec.Temperature, Valid: true}
	}
	if spec.ReasoningEffort != nil {
		s := strings.TrimSpace(*spec.ReasoningEffort)
		if s == "" {
			out.ReasoningEffort = pgtype.Text{}
		} else {
			out.ReasoningEffort = pgtype.Text{String: s, Valid: true}
		}
	}
	return out, nil
}
