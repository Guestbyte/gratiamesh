package eval

import (
	"encoding/json"
)

// CompareSummaries builds baseline vs current comparison JSON (grill §9.7 / §9.10).
func CompareSummaries(baselineSummary, current []byte, th ThresholdsSpec) map[string]any {
	th = NormalizeThresholds(th)
	bRate := summaryPassRate(baselineSummary)
	cRate := summaryPassRate(current)
	deltaPP := (cRate - bRate) * 100
	return map[string]any{
		"baseline_pass_rate":  round3(bRate),
		"pass_rate":           round3(cRate),
		"delta_pp":            round3(deltaPP),
		"regression":          deltaPP <= -th.RegressionDeltaPP,
		"regression_delta_pp": th.RegressionDeltaPP,
	}
}

func summaryPassRate(raw []byte) float64 {
	if len(raw) == 0 {
		return 0
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return 0
	}
	switch v := m["pass_rate"].(type) {
	case float64:
		return v
	case json.Number:
		f, _ := v.Float64()
		return f
	default:
		return 0
	}
}
