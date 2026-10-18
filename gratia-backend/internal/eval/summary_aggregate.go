package eval

import (
	"encoding/json"
	"sort"
	"strings"
)

// JudgeAccumulator collects per-judge stats while a run executes.
type JudgeAccumulator struct {
	byKey map[string]*judgeAcc
}

type judgeAcc struct {
	kind        string
	name        string
	sumScore    float64
	passed      int64
	cases       int64
}

// NewJudgeAccumulator creates an empty accumulator.
func NewJudgeAccumulator() *JudgeAccumulator {
	return &JudgeAccumulator{byKey: make(map[string]*judgeAcc)}
}

// AddCaseScores ingests judge scores from one scored case (infra skips should not call this).
func (a *JudgeAccumulator) AddCaseScores(scores []JudgeScore) {
	if a == nil || len(scores) == 0 {
		return
	}
	for _, s := range scores {
		key := judgeSummaryKey(s)
		acc := a.byKey[key]
		if acc == nil {
			acc = &judgeAcc{kind: s.Kind, name: s.Name}
			a.byKey[key] = acc
		}
		acc.cases++
		acc.sumScore += s.Score
		if s.Passed {
			acc.passed++
		}
	}
}

func judgeSummaryKey(s JudgeScore) string {
	if n := strings.TrimSpace(s.Name); n != "" {
		return n
	}
	return s.Kind
}

// JudgesSummaryMap returns summary.judges JSON shape (stable key order).
func (a *JudgeAccumulator) JudgesSummaryMap() map[string]any {
	if a == nil || len(a.byKey) == 0 {
		return nil
	}
	keys := make([]string, 0, len(a.byKey))
	for k := range a.byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]any, len(keys))
	for _, k := range keys {
		acc := a.byKey[k]
		avg := 0.0
		passRate := 0.0
		if acc.cases > 0 {
			avg = acc.sumScore / float64(acc.cases)
			passRate = float64(acc.passed) / float64(acc.cases)
		}
		entry := map[string]any{
			"kind":       acc.kind,
			"avg_score":  round3(avg),
			"pass_rate":  round3(passRate),
			"cases":      acc.cases,
			"passed":     acc.passed,
		}
		if acc.name != "" && acc.name != acc.kind {
			entry["name"] = acc.name
		}
		out[k] = entry
	}
	return out
}

// LatencyAccumulator tracks latency stats for scored cases.
type LatencyAccumulator struct {
	sum   int64
	count int64
	max   int
}

// Add records one case latency in milliseconds.
func (l *LatencyAccumulator) Add(latencyMs int) {
	if l == nil || latencyMs <= 0 {
		return
	}
	l.sum += int64(latencyMs)
	l.count++
	if latencyMs > l.max {
		l.max = latencyMs
	}
}

// SummaryFields returns latency_ms_avg / latency_ms_max for run summary.
func (l *LatencyAccumulator) SummaryFields() map[string]any {
	if l == nil || l.count == 0 {
		return nil
	}
	avg := float64(l.sum) / float64(l.count)
	return map[string]any{
		"latency_ms_avg": round3(avg),
		"latency_ms_max": l.max,
	}
}

// judgesFromSummary extracts the judges object from a run summary JSON blob.
func judgesFromSummary(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	j, ok := m["judges"].(map[string]any)
	if !ok || len(j) == 0 {
		return nil
	}
	return j
}
