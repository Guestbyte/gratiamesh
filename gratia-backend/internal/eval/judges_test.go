package eval_test

import (
	"encoding/json"
	"testing"

	"gratia/internal/eval"
)

func TestRunDeterministicJudges_ExactContainsSimilarity(t *testing.T) {
	specs := []eval.JudgeSpec{
		{Kind: eval.JudgeExactMatch, Primary: true},
		{Kind: eval.JudgeContains},
		{Kind: eval.JudgeSimilarity},
	}
	in := eval.JudgeCaseInput{
		Query:          "vacaciones",
		ExpectedAnswer: "25 días laborables",
		Response:       "25 días laborables",
	}
	scores := eval.RunDeterministicJudges(specs, in)
	if len(scores) != 3 {
		t.Fatalf("scores=%d", len(scores))
	}
	if !scores[0].Passed || scores[0].Score != 1 {
		t.Fatalf("exact=%+v", scores[0])
	}
	if !scores[1].Passed {
		t.Fatalf("contains=%+v", scores[1])
	}
	if !scores[2].Passed || scores[2].Score < 0.5 {
		t.Fatalf("similarity=%+v", scores[2])
	}

	in.Response = "tiene bastantes días"
	scores = eval.RunDeterministicJudges(specs, in)
	if scores[0].Passed || scores[1].Passed {
		t.Fatalf("expected fail exact/contains: %+v", scores)
	}
}

func TestAggregateCasePass_AdherencePrimary(t *testing.T) {
	scores := []eval.JudgeScore{
		{Kind: eval.JudgeExactMatch, Passed: false, Score: 0},
		{Kind: eval.JudgeLLMAdherence, Primary: true, Score: 4.5, Passed: true},
	}
	j := eval.AggregateCasePass(scores, 4)
	if !j.Passed {
		t.Fatal("primary adherence should pass case")
	}
	j = eval.AggregateCasePass(scores, 5)
	if j.Passed {
		t.Fatal("adherence below min should fail")
	}
}

func TestIsLLMJudgeKind_Relevance(t *testing.T) {
	if !eval.IsLLMJudgeKind(eval.JudgeLLMRelevance) {
		t.Fatal("llm_relevance should be LLM judge")
	}
}

func TestCompareSummaries_Regression(t *testing.T) {
	base, _ := json.Marshal(map[string]any{"pass_rate": 0.90})
	cur, _ := json.Marshal(map[string]any{"pass_rate": 0.80})
	comp := eval.CompareSummaries(base, cur, eval.ThresholdsSpec{RegressionDeltaPP: 5})
	if comp["regression"] != true {
		t.Fatalf("expected regression: %+v", comp)
	}
	delta, _ := comp["delta_pp"].(float64)
	if delta > -9.9 || delta < -10.1 {
		t.Fatalf("delta_pp=%v", delta)
	}
}

func TestParseJudgeJSONViaScore(t *testing.T) {
	// ScoreLLMAdherence with nil model → soft fail.
	js := eval.ScoreLLMAdherence(nil, nil, eval.JudgeSpec{Kind: eval.JudgeLLMAdherence, Primary: true}, eval.JudgeCaseInput{
		Query: "q", Response: "r", ExpectedBehavior: "be helpful",
	})
	if js.Passed || js.Reason == "" {
		t.Fatalf("%+v", js)
	}
}
