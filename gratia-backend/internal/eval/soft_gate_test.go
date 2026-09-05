package eval_test

import (
	"encoding/json"
	"testing"

	"gratia/internal/eval"
)

func TestSoftGateFromRun_PassRate(t *testing.T) {
	th, _ := json.Marshal(eval.ThresholdsSpec{PassRateMin: 0.8})
	sum, _ := json.Marshal(map[string]any{"pass_rate": 0.5})
	w := eval.SoftGateFromRun("faq", th, sum, nil, "suite-1", "run-1")
	if w == nil || w.PassRate != 0.5 {
		t.Fatalf("%+v", w)
	}
}

func TestSoftGateFromRun_Ok(t *testing.T) {
	th, _ := json.Marshal(eval.ThresholdsSpec{PassRateMin: 0.5})
	sum, _ := json.Marshal(map[string]any{"pass_rate": 0.9})
	if w := eval.SoftGateFromRun("faq", th, sum, nil, "s", "r"); w != nil {
		t.Fatalf("unexpected %+v", w)
	}
}

func TestNormalizeSchedulePreset(t *testing.T) {
	if _, err := eval.NormalizeSchedulePreset("hourly"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := eval.NormalizeSchedulePreset("1h"); err == nil {
		t.Fatal("expected error for 1h")
	}
	s, err := eval.NormalizeSchedulePreset("7d")
	if err != nil || s != "7d" {
		t.Fatalf("%s %v", s, err)
	}
}
