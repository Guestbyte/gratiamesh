package costestimate

// Lookup returns the provider-specific price ("provider/model") when configured,
// otherwise the price for the exact model name.
func Lookup(prices map[string]ModelPrice, provider, model string) (ModelPrice, bool) {
	if model == "" {
		return ModelPrice{}, false
	}
	if provider != "" {
		if p, ok := prices[provider+"/"+model]; ok {
			return p, true
		}
	}
	p, ok := prices[model]
	return p, ok
}

// Cost is the canonical USD cost for a number of tokens.
func (p ModelPrice) Cost(inputTokens, outputTokens int64) float64 {
	return (float64(inputTokens)*p.InputUSDPerMillionTokens + float64(outputTokens)*p.OutputUSDPerMillionTokens) / 1_000_000
}
