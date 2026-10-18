package eval

import (
	"encoding/json"

	"gratia/internal/costestimate"
)

// PriceTable maps llm.model_name to administrator rates.
type PriceTable map[string]costestimate.ModelPrice

// ParsePriceTable from app_settings.model_prices JSONB.
func ParsePriceTable(raw []byte) PriceTable {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]costestimate.ModelPrice
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

// UsageCostUSD returns USD from token usage when model_name is priced.
func UsageCostUSD(modelName string, prices PriceTable, promptTokens, completionTokens int64) (float64, bool) {
	if prices == nil || modelName == "" {
		return 0, false
	}
	p, ok := prices[modelName]
	if !ok {
		return 0, false
	}
	usd := (float64(promptTokens)*p.InputUSDPerMillionTokens + float64(completionTokens)*p.OutputUSDPerMillionTokens) / 1_000_000
	return round3(usd), true
}

// FallbackTokenCost is the legacy flat estimate when model_prices miss.
func FallbackTokenCost(totalTokens int64, usdPerToken float64) float64 {
	if totalTokens <= 0 {
		return 0
	}
	return round3(float64(totalTokens) * usdPerToken)
}
