// Package promptimprove implements eval-driven system prompt auto-improve jobs.
// Candidates run via eval target_snapshot overrides; agent/suite rows are never mutated.
package promptimprove

import (
	"encoding/json"

	"gratia/internal/eval"
)

const (
	DefaultMaxCycles = 3
	MaxCyclesCap     = 8
	MinCycles        = 1
)

// Strategy IDs for the researcher catalog.
const (
	StrategyClarifyToolUse        = "clarify_tool_use"
	StrategyTightenRAGCite        = "tighten_rag_cite"
	StrategyReduceHallucination   = "reduce_hallucination"
	StrategyFormatContract        = "format_contract"
	StrategyRoleScope             = "role_scope"
	StrategyRecoverFromRegression = "recover_from_regression"
)

// Strategies is the ordered default catalog.
func Strategies() []string {
	return []string{
		StrategyClarifyToolUse,
		StrategyTightenRAGCite,
		StrategyReduceHallucination,
		StrategyFormatContract,
		StrategyRoleScope,
		StrategyRecoverFromRegression,
	}
}

// CycleRecord is one research → eval → accept/reject step.
type CycleRecord struct {
	Index          int            `json:"index"`
	Strategy       string         `json:"strategy"`
	Hypothesis     string         `json:"hypothesis,omitempty"`
	ProposedPrompt string         `json:"proposed_prompt"`
	EvalRunID      string         `json:"eval_run_id,omitempty"`
	PassRate       float64        `json:"pass_rate"`
	JudgeSummary   map[string]any `json:"judge_summary,omitempty"`
	Accepted       bool           `json:"accepted"`
	Regression     bool           `json:"regression"`
	Reason         string               `json:"reason,omitempty"`
	Risks          []string             `json:"risks,omitempty"`
	NewlyFailed    *eval.CaseDiffBucket `json:"newly_failed,omitempty"`
}

// ResearchProposal is the structured researcher output.
type ResearchProposal struct {
	Strategy             string   `json:"strategy"`
	Hypothesis           string   `json:"hypothesis"`
	ProposedSystemPrompt string   `json:"proposed_system_prompt"`
	Risks                []string `json:"risks,omitempty"`
	FocusCaseIDs         []string `json:"focus_case_ids,omitempty"`
}

// Decision is the accept/reject outcome vs best so far.
type Decision struct {
	Accepted   bool
	Regression bool
	Reason     string
}

// MarshalCycles encodes cycle history for JSONB persistence.
func MarshalCycles(cycles []CycleRecord) json.RawMessage {
	if cycles == nil {
		cycles = []CycleRecord{}
	}
	b, _ := json.Marshal(cycles)
	return b
}
