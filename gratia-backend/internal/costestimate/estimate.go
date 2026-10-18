// Package costestimate calculates non-binding per-run projections using
// administrator-configured model prices. It deliberately has no built-in rates.
package costestimate

import (
	"fmt"
	"math"

	"gratia/internal/guardrails"
)

// ModelPrice rates are USD per one million tokens, keyed by the exact model_name
// stored in gratia.llms. Rates are configuration, not a live provider feed.
type ModelPrice struct {
	InputUSDPerMillionTokens  float64 `json:"input_usd_per_million_tokens"`
	OutputUSDPerMillionTokens float64 `json:"output_usd_per_million_tokens"`
}

type Input struct {
	ModelName       string
	SystemPrompt    string
	Description     string
	MaxTokensPerRun int64
	TokenQuota      int64 // Periodic quota, intentionally not used as a per-run cap.
	ModelPrices     map[string]ModelPrice
}

type Result struct {
	ModelName             string  `json:"model_name"`
	EstimatedInputTokens  int64   `json:"estimated_input_tokens"`
	EstimatedOutputTokens int64   `json:"estimated_output_tokens"`
	EstimatedCostUSD      float64 `json:"estimated_cost_usd"`
	PricingAvailable      bool    `json:"pricing_available"`
	PricingSource         string  `json:"pricing_source"`
	PricingMessage        string  `json:"pricing_message,omitempty"`
}

// ValidatePrices rejects ambiguous or unusable configuration instead of
// silently turning malformed prices into a zero-cost estimate.
func ValidatePrices(prices map[string]ModelPrice) error {
	for model, price := range prices {
		if model == "" || math.IsNaN(price.InputUSDPerMillionTokens) || math.IsInf(price.InputUSDPerMillionTokens, 0) || price.InputUSDPerMillionTokens < 0 || math.IsNaN(price.OutputUSDPerMillionTokens) || math.IsInf(price.OutputUSDPerMillionTokens, 0) || price.OutputUSDPerMillionTokens < 0 {
			return fmt.Errorf("invalid model price for %q: rates must be finite, non-negative USD per million tokens", model)
		}
	}
	return nil
}

func Estimate(in Input) (Result, error) {
	result := Result{
		ModelName:     in.ModelName,
		PricingSource: "app_settings.model_prices (administrator-maintained; not a live provider price feed)",
	}
	if err := ValidatePrices(in.ModelPrices); err != nil {
		return Result{}, err
	}
	price, ok := in.ModelPrices[in.ModelName]
	if !ok {
		result.PricingMessage = "No price is configured for this exact model name in app_settings.model_prices; no cost estimate is available."
		return result, nil
	}
	result.EstimatedInputTokens = guardrails.EstimateInputTokens(in.SystemPrompt, in.Description)
	budget := in.MaxTokensPerRun
	if budget <= 0 {
		result.PricingMessage = "A per-run token cap is required: configure run_budget.max_tokens_per_run. Periodic token quotas do not determine per-run cost."
		return result, nil
	}
	if result.EstimatedInputTokens < budget {
		result.EstimatedOutputTokens = budget - result.EstimatedInputTokens
	}
	result.EstimatedCostUSD = (float64(result.EstimatedInputTokens)*price.InputUSDPerMillionTokens + float64(result.EstimatedOutputTokens)*price.OutputUSDPerMillionTokens) / 1_000_000
	result.PricingAvailable = true
	return result, nil
}
