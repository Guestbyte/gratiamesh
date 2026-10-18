package eval

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// FormatSummaryReportLines renders human-readable summary sections for PDF/text export.
func FormatSummaryReportLines(summary, comparison []byte) []string {
	lines := []string{}
	if len(summary) == 0 {
		return []string{"(none)"}
	}
	var s map[string]any
	if err := json.Unmarshal(summary, &s); err != nil {
		return []string{string(summary)}
	}
	if v, ok := s["pass_rate"].(float64); ok {
		lines = append(lines, fmt.Sprintf("Pass rate: %.1f%% (%v/%v scored)",
			v*100, s["passed"], s["scored"]))
	}
	if v, ok := s["latency_ms_avg"].(float64); ok {
		lines = append(lines, fmt.Sprintf("Latency avg: %.0f ms (max %v)", v, s["latency_ms_max"]))
	}
	if src, ok := s["cost_source"].(string); ok && src != "" {
		lines = append(lines, "Cost source: "+src)
	}
	if v, ok := s["total_cost_usd"].(float64); ok {
		lines = append(lines, fmt.Sprintf("Total cost USD: %.4f", v))
	}
	if jm, ok := s["judges"].(map[string]any); ok && len(jm) > 0 {
		lines = append(lines, "", "Judge aggregates:")
		keys := sortedKeys(jm)
		for _, k := range keys {
			entry, _ := jm[k].(map[string]any)
			if entry == nil {
				continue
			}
			lines = append(lines, fmt.Sprintf("  %s: avg_score=%v pass_rate=%.1f%% cases=%v",
				k, entry["avg_score"], judgePassPct(entry), entry["cases"]))
		}
	}
	if len(comparison) > 0 {
		var c map[string]any
		if json.Unmarshal(comparison, &c) == nil {
			lines = append(lines, "", "Comparison vs baseline:")
			if v, ok := c["delta_pp"].(float64); ok {
				lines = append(lines, fmt.Sprintf("  Overall Δ pass rate: %+.1f pp (regression=%v)", v, c["regression"]))
			}
			if deltas, ok := c["judge_deltas"].(map[string]any); ok && len(deltas) > 0 {
				lines = append(lines, "  Judge Δ pass rate (pp):")
				for _, k := range sortedKeys(deltas) {
					e, _ := deltas[k].(map[string]any)
					if e == nil {
						continue
					}
					lines = append(lines, fmt.Sprintf("    %s: %+.1f", k, e["delta_pp"]))
				}
			}
		}
	}
	if len(lines) == 0 {
		b, _ := json.MarshalIndent(s, "", "  ")
		return strings.Split(string(b), "\n")
	}
	return lines
}

func judgePassPct(entry map[string]any) float64 {
	switch v := entry["pass_rate"].(type) {
	case float64:
		return v * 100
	default:
		return 0
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// JudgesFromSummary extracts judges map from summary JSON.
func JudgesFromSummary(summary []byte) map[string]any {
	return judgesFromSummary(summary)
}
