package eval_test

import (
	"encoding/json"
	"testing"

	"gratia/internal/eval"
)

func TestJudgeAccumulator_Summary(t *testing.T) {
	acc := eval.NewJudgeAccumulator()
	acc.AddCaseScores([]eval.JudgeScore{
		{Kind: eval.JudgeExactMatch, Name: "exact_match", Score: 1, Passed: true},
		{Kind: eval.JudgeLLMAdherence, Name: "llm_adherence", Score: 5, Passed: true},
	})
	acc.AddCaseScores([]eval.JudgeScore{
		{Kind: eval.JudgeExactMatch, Name: "exact_match", Score: 0, Passed: false},
		{Kind: eval.JudgeLLMAdherence, Name: "llm_adherence", Score: 3, Passed: false},
	})
	jm := acc.JudgesSummaryMap()
	if jm == nil || len(jm) != 2 {
		t.Fatalf("judges=%v", jm)
	}
	ex, _ := jm["exact_match"].(map[string]any)
	if ex["pass_rate"].(float64) != 0.5 {
		t.Fatalf("exact pass_rate=%v", ex["pass_rate"])
	}
}

func TestCompareSummaries_JudgeDeltas(t *testing.T) {
	base, _ := json.Marshal(map[string]any{
		"pass_rate": 0.9,
		"judges": map[string]any{
			"llm_adherence": map[string]any{"kind": "llm_adherence", "pass_rate": 0.8},
		},
	})
	cur, _ := json.Marshal(map[string]any{
		"pass_rate": 0.85,
		"judges": map[string]any{
			"llm_adherence": map[string]any{"kind": "llm_adherence", "pass_rate": 0.6},
		},
	})
	comp := eval.CompareSummaries(base, cur, eval.ThresholdsSpec{RegressionDeltaPP: 5})
	deltas, ok := comp["judge_deltas"].(map[string]any)
	if !ok {
		t.Fatalf("missing judge_deltas: %+v", comp)
	}
	entry, _ := deltas["llm_adherence"].(map[string]any)
	if entry["delta_pp"].(float64) != -20 {
		t.Fatalf("delta_pp=%v", entry["delta_pp"])
	}
}
