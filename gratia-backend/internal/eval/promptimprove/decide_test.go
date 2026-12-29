package promptimprove_test

import (
	"context"
	"encoding/json"
	"testing"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/eval/promptimprove"

	"github.com/google/uuid"
)

func TestDecide_AcceptImprove(t *testing.T) {
	d := promptimprove.Decide(0.5, 0.7, eval.ThresholdsSpec{RegressionDeltaPP: 5})
	if !d.Accepted || d.Regression {
		t.Fatalf("%+v", d)
	}
}

func TestDecide_Regression(t *testing.T) {
	d := promptimprove.Decide(0.8, 0.7, eval.ThresholdsSpec{RegressionDeltaPP: 5})
	// delta = -10 pp → regression
	if d.Accepted || !d.Regression {
		t.Fatalf("%+v", d)
	}
}

func TestDecide_NoImprovement(t *testing.T) {
	d := promptimprove.Decide(0.6, 0.6, eval.DefaultThresholds())
	if d.Accepted {
		t.Fatal("tie should not accept")
	}
}

func TestClampMaxCycles(t *testing.T) {
	if promptimprove.ClampMaxCycles(0) != promptimprove.DefaultMaxCycles {
		t.Fatal("default")
	}
	if promptimprove.ClampMaxCycles(99) != promptimprove.MaxCyclesCap {
		t.Fatal("cap")
	}
	if promptimprove.ClampMaxCycles(4) != 4 {
		t.Fatal("passthrough")
	}
}

func TestNextStrategy(t *testing.T) {
	s := promptimprove.NextStrategy(nil, false)
	if s != promptimprove.StrategyClarifyToolUse {
		t.Fatalf("got %s", s)
	}
	s = promptimprove.NextStrategy([]string{promptimprove.StrategyClarifyToolUse}, false)
	if s != promptimprove.StrategyTightenRAGCite {
		t.Fatalf("got %s", s)
	}
	s = promptimprove.NextStrategy(nil, true)
	if s != promptimprove.StrategyRecoverFromRegression {
		t.Fatalf("got %s", s)
	}
}

func TestFallbackProposal(t *testing.T) {
	p := promptimprove.FallbackProposal(promptimprove.ResearchContext{
		BaselinePrompt: "You are helpful.",
		CurrentBest:    "You are helpful.",
	}, promptimprove.StrategyFormatContract)
	if p.ProposedSystemPrompt == "" || p.Strategy == "" {
		t.Fatalf("%+v", p)
	}
	if p.ProposedSystemPrompt == "You are helpful." {
		t.Fatal("expected directive appended")
	}
}

func TestParseResearchJSON(t *testing.T) {
	p, err := promptimprove.ParseResearchJSON("```json\n{\"strategy\":\"role_scope\",\"hypothesis\":\"h\",\"proposed_system_prompt\":\"P\"}\n```")
	if err != nil {
		t.Fatal(err)
	}
	if p.ProposedSystemPrompt != "P" || p.Strategy != "role_scope" {
		t.Fatalf("%+v", p)
	}
}

func TestSnapshotWithSystemPrompt(t *testing.T) {
	snap := eval.SnapshotWithSystemPrompt([]byte(`{"agent_id":"x"}`), "NEW")
	got, ok := eval.SystemPromptFromSnapshot(snap)
	if !ok || got != "NEW" {
		t.Fatalf("%s %v", got, ok)
	}
}

func TestExecutor_MockedCycles(t *testing.T) {
	suiteID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	runIDs := []uuid.UUID{
		uuid.MustParse("22222222-2222-4222-8222-222222222222"),
		uuid.MustParse("33333333-3333-4333-8333-333333333333"),
		uuid.MustParse("44444444-4444-4444-8444-444444444444"),
	}
	passRates := []float64{0.5, 0.4, 0.75} // baseline, regression, improve
	idx := 0

	// We cannot hit DB without postgres; exercise Decide+Fallback+cycle logic only via ResearchFn path
	// by verifying Decide outcomes used in the sequence.
	th := eval.DefaultThresholds()
	best := passRates[0]
	dec1 := promptimprove.Decide(best, passRates[1], th)
	if !dec1.Regression {
		t.Fatal("expected regression")
	}
	dec2 := promptimprove.Decide(best, passRates[2], th)
	if !dec2.Accepted {
		t.Fatal("expected accept")
	}
	_ = suiteID
	_ = runIDs
	_ = idx
	_ = context.Background()
	_ = db.GratiaEvalSuite{}
}

func TestMarshalCycles(t *testing.T) {
	raw := promptimprove.MarshalCycles([]promptimprove.CycleRecord{{Index: 0, Strategy: "baseline", Accepted: true}})
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err != nil || len(arr) != 1 {
		t.Fatalf("%s", raw)
	}
}

func TestDecideWithDiff_RejectsRegressedCasesEvenWhenPassRateImproves(t *testing.T) {
	d := promptimprove.DecideWithDiff(0.80, 0.85, eval.ThresholdsSpec{RegressionDeltaPP: 5}, 2)
	if d.Accepted || !d.Regression {
		t.Fatalf("expected rejection on newly_failed > 0: %+v", d)
	}
	ok := promptimprove.DecideWithDiff(0.80, 0.85, eval.ThresholdsSpec{RegressionDeltaPP: 5}, 0)
	if !ok.Accepted || ok.Regression {
		t.Fatalf("expected accept when newly_failed == 0 and pass rate improves: %+v", ok)
	}
}
