package promptimprove

import (
	"fmt"

	"gratia/internal/eval"
)

// Decide accepts a candidate when pass rate improves without case-level regressions.
func Decide(bestPassRate, candidatePassRate float64, th eval.ThresholdsSpec) Decision {
	return DecideWithDiff(bestPassRate, candidatePassRate, th, 0)
}

// DecideWithDiff rejects any candidate that breaks previously passing cases (newlyFailed > 0),
// even when aggregate pass rate improves.
func DecideWithDiff(bestPassRate, candidatePassRate float64, th eval.ThresholdsSpec, newlyFailed int) Decision {
	th = eval.NormalizeThresholds(th)
	if newlyFailed > 0 {
		return Decision{
			Accepted:   false,
			Regression: true,
			Reason:     fmt.Sprintf("rejected: %d previously passing case(s) regressed", newlyFailed),
		}
	}
	deltaPP := (candidatePassRate - bestPassRate) * 100
	if deltaPP <= -th.RegressionDeltaPP {
		return Decision{
			Accepted:   false,
			Regression: true,
			Reason:     "regression vs best pass rate",
		}
	}
	if candidatePassRate < th.PassRateMin && bestPassRate >= th.PassRateMin {
		return Decision{
			Accepted:   false,
			Regression: true,
			Reason:     "candidate below pass_rate_min while best meets it",
		}
	}
	if candidatePassRate > bestPassRate {
		return Decision{Accepted: true, Reason: "improved pass rate"}
	}
	return Decision{Accepted: false, Reason: "no improvement"}
}

// ClampMaxCycles bounds configured cycles.
func ClampMaxCycles(n int) int {
	if n < MinCycles {
		return DefaultMaxCycles
	}
	if n > MaxCyclesCap {
		return MaxCyclesCap
	}
	return n
}

// NextStrategy picks the first catalog strategy not in failed, or recover after regression.
func NextStrategy(failed []string, lastWasRegression bool) string {
	if lastWasRegression {
		return StrategyRecoverFromRegression
	}
	failedSet := map[string]struct{}{}
	for _, f := range failed {
		failedSet[f] = struct{}{}
	}
	for _, s := range Strategies() {
		if s == StrategyRecoverFromRegression {
			continue
		}
		if _, ok := failedSet[s]; !ok {
			return s
		}
	}
	return StrategyFormatContract
}
