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

func TestRunDeterministicJudges_ToolAndNotContains(t *testing.T) {
	specs := []eval.JudgeSpec{
		{Kind: eval.JudgeToolCalled, Name: "tool_called:lookup_definition", Required: true, Config: map[string]any{"tool": "lookup_definition"}},
		{Kind: eval.JudgeToolNotCalled, Name: "tool_not_called:execute_sql", Config: map[string]any{"tool": "execute_sql"}},
		{Kind: eval.JudgeNotContains, Name: "not_contains", Config: map[string]any{"text": "no tengo información"}},
	}

	// Case 1: matching tool (different casing), forbidden tool absent, forbidden text absent.
	in := eval.JudgeCaseInput{
		Response:      "El margen bruto es 42%.",
		ToolsExecuted: []string{"LOOKUP_DEFINITION", "search_knowledge"},
	}
	scores := eval.RunDeterministicJudges(specs, in)
	if len(scores) != 3 {
		t.Fatalf("scores=%d", len(scores))
	}
	for i, s := range scores {
		if !s.Passed || s.Score != 1 {
			t.Fatalf("case1 score[%d] expected pass: %+v", i, s)
		}
	}

	// Case 2: required tool missing, forbidden tool called, forbidden text present (case-insensitive).
	in2 := eval.JudgeCaseInput{
		Response:      "Lo siento, NO TENGO INFORMACIÓN sobre eso.",
		ToolsExecuted: []string{"execute_sql"},
	}
	scores2 := eval.RunDeterministicJudges(specs, in2)
	for i, s := range scores2 {
		if s.Passed || s.Score != 0 {
			t.Fatalf("case2 score[%d] expected fail: %+v", i, s)
		}
	}

	// Case 3: no trace (LLM target or error) -> tool_called fails, tool_not_called passes.
	in3 := eval.JudgeCaseInput{
		Response:       "respuesta limpia",
		ExpectedAnswer: "prohibido",
	}
	scores3 := eval.RunDeterministicJudges([]eval.JudgeSpec{
		{Kind: eval.JudgeToolCalled, Config: map[string]any{"tool": "lookup_definition"}},
		{Kind: eval.JudgeToolNotCalled, Config: map[string]any{"tool": "execute_sql"}},
		{Kind: eval.JudgeNotContains}, // fallback to expected_answer
	}, in3)
	if scores3[0].Passed || scores3[0].Reason != "sin traza de tools" {
		t.Fatalf("expected tool_called fail without trace: %+v", scores3[0])
	}
	if !scores3[1].Passed {
		t.Fatalf("expected tool_not_called pass without trace: %+v", scores3[1])
	}
	if !scores3[2].Passed {
		t.Fatalf("expected not_contains fallback to expected_answer pass: %+v", scores3[2])
	}
}

func TestDiffCases_RegressionsImprovementsAndCap(t *testing.T) {
	base := []eval.CaseOutcome{
		{RowID: "r1", Passed: true, Query: "q1 pass to fail"},
		{RowID: "r2", Passed: false, Query: "q2 fail to pass"},
		{RowID: "r3", Passed: true, Query: "q3 stays pass"},
		{RowID: "r4", Passed: true, Query: "q4 only in base"},
	}
	cur := []eval.CaseOutcome{
		{RowID: "r1", Passed: false, Query: "q1 pass to fail"},
		{RowID: "r2", Passed: true, Query: "q2 fail to pass"},
		{RowID: "r3", Passed: true, Query: "q3 stays pass"},
		{RowID: "r5", Passed: false, Query: "q5 only in cur"},
	}
	diff := eval.DiffCases(base, cur)
	if diff.NewlyFailed.Total != 1 || len(diff.NewlyFailed.Cases) != 1 || diff.NewlyFailed.Cases[0].RowID != "r1" {
		t.Fatalf("newly_failed=%+v", diff.NewlyFailed)
	}
	if diff.NewlyPassed.Total != 1 || len(diff.NewlyPassed.Cases) != 1 || diff.NewlyPassed.Cases[0].RowID != "r2" {
		t.Fatalf("newly_passed=%+v", diff.NewlyPassed)
	}

	// Cap at 50 items while keeping true total.
	var bigBase, bigCur []eval.CaseOutcome
	for i := 0; i < 65; i++ {
		id := string(rune('a'+(i/26))) + string(rune('a'+(i%26)))
		bigBase = append(bigBase, eval.CaseOutcome{RowID: id, Passed: true, Query: "question"})
		bigCur = append(bigCur, eval.CaseOutcome{RowID: id, Passed: false, Query: "question"})
	}
	bigDiff := eval.DiffCases(bigBase, bigCur)
	if bigDiff.NewlyFailed.Total != 65 || len(bigDiff.NewlyFailed.Cases) != eval.MaxCaseDiffItems {
		t.Fatalf("cap failed: total=%d len=%d", bigDiff.NewlyFailed.Total, len(bigDiff.NewlyFailed.Cases))
	}
}
