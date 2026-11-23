package eval_test

import (
	"testing"

	"gratia/internal/eval"
)

func TestApplyGlobalBudgets(t *testing.T) {
	b := eval.BudgetsSpec{Concurrency: 8, MaxCostUSD: 25}
	g := eval.OperationalConfig{MaxConcurrency: intPtr(3), MaxCostUSDPerRun: floatPtr(12)}
	out := eval.ApplyGlobalBudgets(b, g)
	if out.Concurrency != 3 || out.MaxCostUSD != 12 {
		t.Fatalf("got %+v", out)
	}
}

func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }
