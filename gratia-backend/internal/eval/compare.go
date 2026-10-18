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
	out := map[string]any{
		"baseline_pass_rate":  round3(bRate),
		"pass_rate":           round3(cRate),
		"delta_pp":            round3(deltaPP),
		"regression":          deltaPP <= -th.RegressionDeltaPP,
		"regression_delta_pp": th.RegressionDeltaPP,
	}
	if deltas := compareJudgeSummaries(judgesFromSummary(baselineSummary), judgesFromSummary(current)); len(deltas) > 0 {
		out["judge_deltas"] = deltas
	}
	return out
}

// compareJudgeSummaries builds per-judge pass_rate delta (pp) for keys present in both runs.
func compareJudgeSummaries(baseline, current map[string]any) map[string]any {
	if len(baseline) == 0 || len(current) == 0 {
		return nil
	}
	out := make(map[string]any)
	for key, curVal := range current {
		baseVal, ok := baseline[key]
		if !ok {
			continue
		}
		bRate := judgeEntryPassRate(baseVal)
		cRate := judgeEntryPassRate(curVal)
		if bRate < 0 || cRate < 0 {
			continue
		}
		entry := map[string]any{
			"baseline_pass_rate": round3(bRate),
			"pass_rate":          round3(cRate),
			"delta_pp":           round3((cRate - bRate) * 100),
		}
		if kind := judgeEntryKind(curVal); kind != "" {
			entry["kind"] = kind
		}
		out[key] = entry
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func judgeEntryPassRate(v any) float64 {
	m, ok := v.(map[string]any)
	if !ok {
		return -1
	}
	switch x := m["pass_rate"].(type) {
	case float64:
		return x
	case json.Number:
		f, _ := x.Float64()
		return f
	default:
		return -1
	}
}

func judgeEntryKind(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	if k, ok := m["kind"].(string); ok {
		return k
	}
	return ""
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
