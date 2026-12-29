package eval_test

import (
	"testing"

	"gratia/internal/eval"
)

func TestNormalizeSuite_Defaults(t *testing.T) {
	in := eval.SuiteInput{
		Name:                   "Acme FAQ regression",
		DatasetID:              "00000000-0000-0000-0000-000000000001",
		PinnedDatasetVersionID: "00000000-0000-0000-0000-000000000002",
		TargetKind:             "agent",
		TargetAgentID:          "00000000-0000-0000-0000-000000000003",
	}
	if err := eval.NormalizeSuite(&in); err != nil {
		t.Fatal(err)
	}
	if len(in.Judges) != 4 {
		t.Fatalf("judges=%d", len(in.Judges))
	}
	primary := 0
	for _, j := range in.Judges {
		if j.Primary {
			primary++
			if j.Kind != eval.JudgeLLMAdherence {
				t.Fatalf("primary=%s", j.Kind)
			}
		}
	}
	if primary != 1 {
		t.Fatalf("primary count=%d", primary)
	}
	if in.Budgets.Concurrency != eval.DefaultConcurrency {
		t.Fatalf("concurrency=%d", in.Budgets.Concurrency)
	}
	if in.Thresholds.AdherenceMin != eval.DefaultAdherenceMin {
		t.Fatalf("adherence=%v", in.Thresholds.AdherenceMin)
	}
	if in.CompareBaseline != "last_success" {
		t.Fatalf("baseline=%s", in.CompareBaseline)
	}
}

func TestNormalizeSuite_RequiresAgent(t *testing.T) {
	in := eval.SuiteInput{
		Name:                   "x",
		DatasetID:              "00000000-0000-0000-0000-000000000001",
		PinnedDatasetVersionID: "00000000-0000-0000-0000-000000000002",
		TargetKind:             "agent",
	}
	if err := eval.NormalizeSuite(&in); err == nil {
		t.Fatal("expected error")
	}
}

func TestNormalizeSuite_LLMTarget(t *testing.T) {
	in := eval.SuiteInput{
		Name:                   "llm-bench",
		DatasetID:              "00000000-0000-0000-0000-000000000001",
		PinnedDatasetVersionID: "00000000-0000-0000-0000-000000000002",
		TargetKind:             "llm",
		TargetLLMID:            "00000000-0000-0000-0000-000000000003",
		TargetAgentID:          "should-clear",
	}
	if err := eval.NormalizeSuite(&in); err != nil {
		t.Fatal(err)
	}
	if in.TargetAgentID != "" {
		t.Fatalf("agent should clear: %s", in.TargetAgentID)
	}
}

func TestNormalizeSuite_RequiresLLM(t *testing.T) {
	in := eval.SuiteInput{
		Name:                   "x",
		DatasetID:              "00000000-0000-0000-0000-000000000001",
		PinnedDatasetVersionID: "00000000-0000-0000-0000-000000000002",
		TargetKind:             "llm",
	}
	if err := eval.NormalizeSuite(&in); err == nil {
		t.Fatal("expected error")
	}
}

func TestNormalizeSuite_LLMCustomRequiresPrompt(t *testing.T) {
	base := eval.SuiteInput{
		Name:                   "custom-judge",
		DatasetID:              "00000000-0000-0000-0000-000000000001",
		PinnedDatasetVersionID: "00000000-0000-0000-0000-000000000002",
		TargetKind:             "agent",
		TargetAgentID:          "00000000-0000-0000-0000-000000000003",
		Judges: []eval.JudgeSpec{
			{Kind: eval.JudgeLLMCustom, Primary: true},
		},
	}
	if err := eval.NormalizeSuite(&base); err == nil {
		t.Fatal("expected error without system_prompt")
	}
	ok := base
	ok.Judges = []eval.JudgeSpec{
		{Kind: eval.JudgeLLMCustom, Primary: true, Config: map[string]any{"system_prompt": "Score 1-5 JSON."}},
	}
	if err := eval.NormalizeSuite(&ok); err != nil {
		t.Fatal(err)
	}
}

func TestJudgeCatalog_IncludesCustom(t *testing.T) {
	cat := eval.JudgeCatalog()
	if len(cat) < 5 {
		t.Fatalf("catalog len=%d", len(cat))
	}
	var found bool
	for _, e := range cat {
		if e.Kind == eval.JudgeLLMCustom {
			found = true
			if !e.NeedsLLM {
				t.Fatal("llm_custom should need LLM")
			}
			break
		}
	}
	if !found {
		t.Fatal("llm_custom missing from catalog")
	}
}

func TestNeedsLLMJudge(t *testing.T) {
	if eval.NeedsLLMJudge([]eval.JudgeSpec{{Kind: eval.JudgeExactMatch}}) {
		t.Fatal("exact should not need LLM")
	}
	if !eval.NeedsLLMJudge([]eval.JudgeSpec{{Kind: eval.JudgeLLMCustom}}) {
		t.Fatal("llm_custom should need LLM")
	}
}

func TestNormalizeBudgets_Clamp(t *testing.T) {
	b := eval.NormalizeBudgets(eval.BudgetsSpec{Concurrency: 99, TimeoutPerCaseSec: 999})
	if b.Concurrency != eval.MaxConcurrency {
		t.Fatalf("concurrency=%d", b.Concurrency)
	}
	if b.TimeoutPerCaseSec != eval.MaxTimeoutPerCaseSec {
		t.Fatalf("timeout=%d", b.TimeoutPerCaseSec)
	}
}

func TestNormalizeSuite_ToolAndNotContainsJudges(t *testing.T) {
	mk := func(judges []eval.JudgeSpec) eval.SuiteInput {
		return eval.SuiteInput{
			Name:                   "Tool judge suite",
			DatasetID:              "00000000-0000-0000-0000-000000000001",
			PinnedDatasetVersionID: "00000000-0000-0000-0000-000000000002",
			TargetKind:             "agent",
			TargetAgentID:          "00000000-0000-0000-0000-000000000003",
			Judges:                 judges,
		}
	}

	// Unknown kind rejected.
	bad := mk([]eval.JudgeSpec{{Kind: "unknown_kind"}})
	if err := eval.NormalizeSuite(&bad); err == nil {
		t.Fatal("expected error for unknown judge kind")
	}

	// tool_called without config.tool rejected.
	noTool := mk([]eval.JudgeSpec{{Kind: eval.JudgeToolCalled}})
	if err := eval.NormalizeSuite(&noTool); err == nil {
		t.Fatal("expected error for tool_called without config.tool")
	}

	// Valid tool_called, tool_not_called, not_contains with auto-generated names.
	ok := mk([]eval.JudgeSpec{
		{Kind: eval.JudgeToolCalled, Required: true, Config: map[string]any{"tool": " lookup_definition "}},
		{Kind: eval.JudgeToolNotCalled, Config: map[string]any{"tool": "execute_sql"}},
		{Kind: eval.JudgeNotContains, Config: map[string]any{"text": "error"}},
	})
	if err := eval.NormalizeSuite(&ok); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok.Judges[0].Name != "tool_called:lookup_definition" {
		t.Fatalf("auto name=%q", ok.Judges[0].Name)
	}
	if ok.Judges[1].Name != "tool_not_called:execute_sql" {
		t.Fatalf("auto name=%q", ok.Judges[1].Name)
	}
	if ok.Judges[2].Name != "not_contains" {
		t.Fatalf("auto name=%q", ok.Judges[2].Name)
	}
}
