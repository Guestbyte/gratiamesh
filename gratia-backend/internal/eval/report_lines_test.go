package eval_test

import (
	"encoding/json"
	"strings"
	"testing"

	"gratia/internal/eval"
)

func TestFormatSummaryReportLines_Judges(t *testing.T) {
	sum, _ := json.Marshal(map[string]any{
		"pass_rate": 0.8, "passed": 8, "scored": 10,
		"judges": map[string]any{
			"llm_adherence": map[string]any{"avg_score": 4.2, "pass_rate": 0.75, "cases": 10},
		},
		"cost_source": "model_prices",
	})
	comp, _ := json.Marshal(map[string]any{
		"judge_deltas": map[string]any{
			"llm_adherence": map[string]any{"delta_pp": -10},
		},
	})
	lines := eval.FormatSummaryReportLines(sum, comp)
	text := strings.Join(lines, "\n")
	if !strings.Contains(text, "Judge aggregates") || !strings.Contains(text, "llm_adherence") {
		t.Fatalf("%s", text)
	}
}
