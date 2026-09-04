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

func TestNormalizeBudgets_Clamp(t *testing.T) {
	b := eval.NormalizeBudgets(eval.BudgetsSpec{Concurrency: 99, TimeoutPerCaseSec: 999})
	if b.Concurrency != eval.MaxConcurrency {
		t.Fatalf("concurrency=%d", b.Concurrency)
	}
	if b.TimeoutPerCaseSec != eval.MaxTimeoutPerCaseSec {
		t.Fatalf("timeout=%d", b.TimeoutPerCaseSec)
	}
}
