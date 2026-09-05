package eval

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ValidSchedulePresets for suite.schedule_cron (day intervals; not 5-field crontab).
var ValidSchedulePresets = map[string]struct{}{
	"1d":  {},
	"2d":  {},
	"3d":  {},
	"7d":  {},
	"14d": {},
	"30d": {},
}

var legacySchedulePresets = map[string]string{
	"24h": "1d",
}

var deprecatedHourlyPresets = map[string]struct{}{
	"15m": {},
	"1h":  {},
	"6h":  {},
}

// NormalizeSchedulePreset validates/normalizes schedule_cron when scheduling is used.
func NormalizeSchedulePreset(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if mapped, ok := legacySchedulePresets[s]; ok {
		s = mapped
	}
	if _, ok := deprecatedHourlyPresets[s]; ok {
		return "", fmt.Errorf(
			"schedule preset %s is no longer supported; use day intervals: 1d, 2d, 3d, 7d, 14d, 30d",
			s,
		)
	}
	if _, ok := ValidSchedulePresets[s]; !ok {
		return "", fmt.Errorf("schedule_cron must be one of 1d, 2d, 3d, 7d, 14d, 30d")
	}
	return s, nil
}

// EvalWarning is a soft advisory returned on agent save (does not block).
type EvalWarning struct {
	SuiteID     string  `json:"suite_id"`
	RunID       string  `json:"run_id,omitempty"`
	PassRate    float64 `json:"pass_rate"`
	PassRateMin float64 `json:"pass_rate_min"`
	Regression  bool    `json:"regression,omitempty"`
	Message     string  `json:"message"`
}

// SoftGateFromRun checks latest completed run against suite thresholds.
// Returns nil when there is nothing to warn about.
func SoftGateFromRun(suiteName string, thresholdsJSON, summaryJSON, comparisonJSON []byte, suiteID, runID string) *EvalWarning {
	var th ThresholdsSpec
	_ = json.Unmarshal(thresholdsJSON, &th)
	th = NormalizeThresholds(th)

	passRate := summaryPassRate(summaryJSON)
	regression := false
	if len(comparisonJSON) > 0 {
		var comp map[string]any
		if json.Unmarshal(comparisonJSON, &comp) == nil {
			if r, ok := comp["regression"].(bool); ok {
				regression = r
			}
		}
	}

	failPass := th.PassRateMin > 0 && passRate < th.PassRateMin
	if !failPass && !regression {
		return nil
	}

	msg := fmt.Sprintf("Eval suite %q last run failed soft gate", suiteName)
	if failPass {
		msg = fmt.Sprintf("Eval suite %q pass_rate=%.2f below min=%.2f", suiteName, passRate, th.PassRateMin)
	} else if regression {
		msg = fmt.Sprintf("Eval suite %q shows regression vs baseline", suiteName)
	}
	return &EvalWarning{
		SuiteID:     suiteID,
		RunID:       runID,
		PassRate:    round3(passRate),
		PassRateMin: th.PassRateMin,
		Regression:  regression,
		Message:     msg,
	}
}
