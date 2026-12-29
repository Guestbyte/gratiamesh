package eval

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Target kinds.
const (
	TargetKindAgent = "agent"
	TargetKindLLM   = "llm"
)

// Judge kinds (MVP + schema extensibility).
const (
	JudgeExactMatch    = "exact_match"
	JudgeContains      = "contains"
	JudgeNotContains   = "not_contains"
	JudgeSimilarity    = "similarity"
	JudgeToolCalled    = "tool_called"
	JudgeToolNotCalled = "tool_not_called"
	JudgeLLMAdherence  = "llm_adherence"
	JudgeLLMRelevance  = "llm_relevance"
	JudgeLLMCustom     = "llm_custom"
)

// Budget / threshold defaults (grill §9.10 / §9.12).
const (
	DefaultConcurrency       = 3
	MaxConcurrency           = 10
	DefaultMaxCostUSD        = 10.0
	DefaultTimeoutPerCaseSec = 120
	MaxTimeoutPerCaseSec     = 300
	DefaultAdherenceMin      = 4.0
	DefaultRegressionDeltaPP = 5.0
)

// JudgeSpec is one entry in suite.judges JSON.
type JudgeSpec struct {
	Kind     string         `json:"kind"`
	Name     string         `json:"name,omitempty"`
	Required bool           `json:"required,omitempty"`
	Primary  bool           `json:"primary,omitempty"`
	Config   map[string]any `json:"config,omitempty"`
}

// BudgetsSpec is suite.budgets JSON.
type BudgetsSpec struct {
	Concurrency       int     `json:"concurrency"`
	MaxCostUSD        float64 `json:"max_cost_usd"`
	MaxTokens         *int64  `json:"max_tokens,omitempty"`
	TimeoutPerCaseSec int     `json:"timeout_per_case_sec"`
}

// ThresholdsSpec is suite.thresholds JSON.
type ThresholdsSpec struct {
	AdherenceMin      float64 `json:"adherence_min"`
	RegressionDeltaPP float64 `json:"regression_delta_pp"`
	PassRateMin       float64 `json:"pass_rate_min"`
}

// SuiteInput is the validated create/update payload (before DB).
type SuiteInput struct {
	Name                    string
	Description             string
	DatasetID               string
	PinnedDatasetVersionID  string
	UseLatestDatasetVersion bool
	TargetKind              string
	TargetAgentID           string
	TargetLLMID             string
	TargetOverrides         json.RawMessage
	JudgeLLMID              string
	Judges                  []JudgeSpec
	Budgets                 BudgetsSpec
	Thresholds              ThresholdsSpec
	CompareBaseline         string
	ScheduleCron            string
	ScheduleEnabled         bool
}

// DefaultJudges returns MVP judge set with llm_adherence as primary.
func DefaultJudges() []JudgeSpec {
	return []JudgeSpec{
		{Kind: JudgeExactMatch, Name: JudgeExactMatch},
		{Kind: JudgeContains, Name: JudgeContains},
		{Kind: JudgeSimilarity, Name: JudgeSimilarity},
		{Kind: JudgeLLMAdherence, Name: JudgeLLMAdherence, Primary: true},
	}
}

// DefaultBudgets returns grill defaults.
func DefaultBudgets() BudgetsSpec {
	return BudgetsSpec{
		Concurrency:       DefaultConcurrency,
		MaxCostUSD:        DefaultMaxCostUSD,
		TimeoutPerCaseSec: DefaultTimeoutPerCaseSec,
	}
}

// DefaultThresholds returns grill defaults.
func DefaultThresholds() ThresholdsSpec {
	return ThresholdsSpec{
		AdherenceMin:      DefaultAdherenceMin,
		RegressionDeltaPP: DefaultRegressionDeltaPP,
		PassRateMin:       0,
	}
}

var validJudgeKinds = map[string]struct{}{
	JudgeExactMatch:    {},
	JudgeContains:      {},
	JudgeNotContains:   {},
	JudgeSimilarity:    {},
	JudgeToolCalled:    {},
	JudgeToolNotCalled: {},
	JudgeLLMAdherence:  {},
	JudgeLLMRelevance:  {},
	JudgeLLMCustom:     {},
}

// NormalizeSuite applies defaults and validates suite fields.
func NormalizeSuite(in *SuiteInput) error {
	if in == nil {
		return fmt.Errorf("suite input required")
	}
	in.Name = strings.TrimSpace(in.Name)
	if err := ValidateDatasetName(in.Name); err != nil {
		return fmt.Errorf("suite name: %w", err)
	}
	in.Description = strings.TrimSpace(in.Description)
	if len(in.Description) > MaxDescriptionLen {
		return fmt.Errorf("description too long")
	}
	if strings.TrimSpace(in.DatasetID) == "" {
		return fmt.Errorf("dataset_id required")
	}
	if strings.TrimSpace(in.PinnedDatasetVersionID) == "" {
		return fmt.Errorf("pinned_dataset_version_id required")
	}

	in.TargetKind = strings.TrimSpace(strings.ToLower(in.TargetKind))
	if in.TargetKind == "" {
		in.TargetKind = TargetKindAgent
	}
	switch in.TargetKind {
	case TargetKindAgent:
		if strings.TrimSpace(in.TargetAgentID) == "" {
			return fmt.Errorf("target_agent_id required when target_kind=agent")
		}
		in.TargetLLMID = ""
	case TargetKindLLM:
		if strings.TrimSpace(in.TargetLLMID) == "" {
			return fmt.Errorf("target_llm_id required when target_kind=llm")
		}
		in.TargetAgentID = ""
	default:
		return fmt.Errorf("target_kind must be agent or llm")
	}

	if len(in.Judges) == 0 {
		in.Judges = DefaultJudges()
	}
	primaryCount := 0
	for i := range in.Judges {
		j := &in.Judges[i]
		j.Kind = strings.TrimSpace(strings.ToLower(j.Kind))
		if _, ok := validJudgeKinds[j.Kind]; !ok {
			return fmt.Errorf("unsupported judge kind: %s", j.Kind)
		}
		if j.Kind == JudgeToolCalled || j.Kind == JudgeToolNotCalled {
			tool := ""
			if j.Config != nil {
				if t, ok := j.Config["tool"].(string); ok {
					tool = strings.TrimSpace(t)
				}
			}
			if tool == "" {
				return fmt.Errorf("judge %s requires config.tool", j.Kind)
			}
			j.Config["tool"] = tool
			if strings.TrimSpace(j.Name) == "" {
				j.Name = j.Kind + ":" + tool
			}
		}
		if strings.TrimSpace(j.Name) == "" {
			j.Name = j.Kind
		}
		if j.Kind == JudgeLLMCustom {
			prompt := ""
			if j.Config != nil {
				if p, ok := j.Config["system_prompt"].(string); ok {
					prompt = strings.TrimSpace(p)
				}
			}
			if prompt == "" {
				return fmt.Errorf("judge llm_custom requires config.system_prompt")
			}
		}
		if j.Primary {
			primaryCount++
		}
	}
	if primaryCount == 0 {
		// Prefer llm_adherence as primary when present.
		for i := range in.Judges {
			if in.Judges[i].Kind == JudgeLLMAdherence {
				in.Judges[i].Primary = true
				primaryCount = 1
				break
			}
		}
	}
	if primaryCount == 0 && len(in.Judges) > 0 {
		in.Judges[0].Primary = true
		primaryCount = 1
	}
	if primaryCount > 1 {
		return fmt.Errorf("at most one primary judge allowed")
	}

	in.Budgets = NormalizeBudgets(in.Budgets)
	in.Thresholds = NormalizeThresholds(in.Thresholds)

	cb := strings.TrimSpace(strings.ToLower(in.CompareBaseline))
	if cb == "" {
		cb = "last_success"
	}
	if cb != "last_success" && cb != "pinned_run" {
		return fmt.Errorf("compare_baseline must be last_success or pinned_run")
	}
	in.CompareBaseline = cb

	if in.TargetOverrides == nil {
		in.TargetOverrides = json.RawMessage(`{}`)
	}
	return nil
}

// NormalizeBudgets clamps budget fields to safe ranges.
func NormalizeBudgets(b BudgetsSpec) BudgetsSpec {
	out := b
	if out.Concurrency <= 0 {
		out.Concurrency = DefaultConcurrency
	}
	if out.Concurrency > MaxConcurrency {
		out.Concurrency = MaxConcurrency
	}
	if out.MaxCostUSD <= 0 {
		out.MaxCostUSD = DefaultMaxCostUSD
	}
	if out.TimeoutPerCaseSec <= 0 {
		out.TimeoutPerCaseSec = DefaultTimeoutPerCaseSec
	}
	if out.TimeoutPerCaseSec > MaxTimeoutPerCaseSec {
		out.TimeoutPerCaseSec = MaxTimeoutPerCaseSec
	}
	return out
}

// NormalizeThresholds applies defaults for zero values.
func NormalizeThresholds(t ThresholdsSpec) ThresholdsSpec {
	out := t
	if out.AdherenceMin <= 0 {
		out.AdherenceMin = DefaultAdherenceMin
	}
	if out.RegressionDeltaPP <= 0 {
		out.RegressionDeltaPP = DefaultRegressionDeltaPP
	}
	if out.PassRateMin < 0 {
		out.PassRateMin = 0
	}
	if out.PassRateMin > 1 {
		out.PassRateMin = 1
	}
	return out
}

// MarshalJudges encodes judges for JSONB.
func MarshalJudges(j []JudgeSpec) ([]byte, error) {
	return json.Marshal(j)
}

// MarshalBudgets encodes budgets for JSONB.
func MarshalBudgets(b BudgetsSpec) ([]byte, error) {
	return json.Marshal(b)
}

// MarshalThresholds encodes thresholds for JSONB.
func MarshalThresholds(t ThresholdsSpec) ([]byte, error) {
	return json.Marshal(t)
}
