package promptimprove

import "gratia/internal/eval"

// Decide accepts a candidate when pass rate improves (or ties with non-empty improvement
// only when strictly greater). Regression uses suite thresholds vs best so far.
func Decide(bestPassRate, candidatePassRate float64, th eval.ThresholdsSpec) Decision {
	th = eval.NormalizeThresholds(th)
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
