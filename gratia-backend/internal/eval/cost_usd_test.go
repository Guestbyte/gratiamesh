package eval_test

import (
	"testing"

	"gratia/internal/eval"
)

func TestUsageCostUSD(t *testing.T) {
	prices := eval.PriceTable{
		"gpt-test": {InputUSDPerMillionTokens: 1, OutputUSDPerMillionTokens: 2},
	}
	usd, ok := eval.UsageCostUSD("", "gpt-test", prices, 1_000_000, 500_000)
	if !ok || usd != 2 {
		t.Fatalf("usd=%v ok=%v", usd, ok)
	}
}

func TestParsePriceTable(t *testing.T) {
	raw := []byte(`{"m":{"input_usd_per_million_tokens":1,"output_usd_per_million_tokens":1}}`)
	pt := eval.ParsePriceTable(raw)
	if pt == nil || pt["m"].InputUSDPerMillionTokens != 1 {
		t.Fatalf("%v", pt)
	}
}
