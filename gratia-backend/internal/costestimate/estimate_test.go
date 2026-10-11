package costestimate

import (
	"math"
	"testing"
)

func TestEstimateUsesConfiguredModelRatesAndBudget(t *testing.T) {
	got, err := Estimate(Input{
		ModelName: "provider/model-x", SystemPrompt: "abcd", MaxTokensPerRun: 100, TokenQuota: 80,
		ModelPrices: map[string]ModelPrice{"provider/model-x": {InputUSDPerMillionTokens: 2, OutputUSDPerMillionTokens: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.PricingAvailable {
		t.Fatal("expected configured price to be available")
	}
	if got.EstimatedInputTokens != 1 || got.EstimatedOutputTokens != 99 {
		t.Fatalf("tokens = input %d output %d, want 1 and 99", got.EstimatedInputTokens, got.EstimatedOutputTokens)
	}
	want := (1*2.0 + 99*10.0) / 1_000_000
	if math.Abs(got.EstimatedCostUSD-want) > 1e-12 {
		t.Fatalf("cost = %.12f, want %.12f", got.EstimatedCostUSD, want)
	}
}

func TestEstimateDoesNotInventUnknownModelPrice(t *testing.T) {
	got, err := Estimate(Input{ModelName: "provider/unpriced", SystemPrompt: "abcd", MaxTokensPerRun: 100})
	if err != nil {
		t.Fatal(err)
	}
	if got.PricingAvailable || got.EstimatedCostUSD != 0 {
		t.Fatalf("unknown price should not produce a cost: %+v", got)
	}
	if got.PricingMessage == "" || got.PricingSource == "" {
		t.Fatal("unknown pricing and its source must be explained")
	}
}

func TestEstimateRequiresConfiguredRunCap(t *testing.T) {
	got, err := Estimate(Input{ModelName: "model-x", ModelPrices: map[string]ModelPrice{"model-x": {InputUSDPerMillionTokens: 1, OutputUSDPerMillionTokens: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.PricingAvailable || got.EstimatedCostUSD != 0 || got.PricingMessage == "" {
		t.Fatalf("uncapped estimate must be unavailable and explained: %+v", got)
	}
}

func TestEstimateRejectsInvalidConfiguredPrice(t *testing.T) {
	_, err := Estimate(Input{ModelName: "model-x", ModelPrices: map[string]ModelPrice{"model-x": {InputUSDPerMillionTokens: -1}}})
	if err == nil {
		t.Fatal("negative prices must be rejected")
	}
}

func TestEstimateDoesNotTreatPeriodicTokenQuotaAsPerRunCap(t *testing.T) {
	got, err := Estimate(Input{ModelName: "model-x", TokenQuota: 10, SystemPrompt: "abcd", ModelPrices: map[string]ModelPrice{"model-x": {InputUSDPerMillionTokens: 1, OutputUSDPerMillionTokens: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.PricingAvailable || got.EstimatedCostUSD != 0 || got.PricingMessage == "" {
		t.Fatalf("periodic token quota must not be presented as a per-run cap: %+v", got)
	}
}
