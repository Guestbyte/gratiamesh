package eval

import (
	"context"
	"encoding/json"
	"strings"

	"gratia/internal/db"

	"github.com/google/uuid"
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

const (
	// MaxCaseDiffItems caps each per-case diff list persisted in eval_runs.comparison.
	MaxCaseDiffItems = 50
	// MaxCaseDiffQueryLen caps the query preview stored in each CaseDiffItem.
	MaxCaseDiffQueryLen = 160
)

// CaseOutcome is the minimal per-row pass/fail record used for case-level run diffing.
type CaseOutcome struct {
	RowID  string
	Passed bool
	Query  string
}

// CaseDiffItem is one row whose pass/fail outcome flipped between baseline and current.
type CaseDiffItem struct {
	RowID string `json:"row_id"`
	Query string `json:"query,omitempty"`
}

// CaseDiffBucket holds up to MaxCaseDiffItems flipped cases plus the true total count.
type CaseDiffBucket struct {
	Total int            `json:"total"`
	Cases []CaseDiffItem `json:"cases"`
}

// CaseDiff holds cases that regressed (pass→fail) and improved (fail→pass).
type CaseDiff struct {
	NewlyFailed CaseDiffBucket `json:"newly_failed"`
	NewlyPassed CaseDiffBucket `json:"newly_passed"`
}

// DiffCases joins baseline and current outcomes by RowID and lists flipped cases.
func DiffCases(baseline, current []CaseOutcome) CaseDiff {
	diff := CaseDiff{
		NewlyFailed: CaseDiffBucket{Cases: []CaseDiffItem{}},
		NewlyPassed: CaseDiffBucket{Cases: []CaseDiffItem{}},
	}
	if len(baseline) == 0 || len(current) == 0 {
		return diff
	}
	baseByRow := make(map[string]CaseOutcome, len(baseline))
	for _, b := range baseline {
		if b.RowID == "" {
			continue
		}
		baseByRow[b.RowID] = b
	}
	for _, c := range current {
		b, ok := baseByRow[c.RowID]
		if !ok || b.Passed == c.Passed {
			continue
		}
		q := strings.TrimSpace(c.Query)
		if q == "" {
			q = strings.TrimSpace(b.Query)
		}
		item := CaseDiffItem{
			RowID: c.RowID,
			Query: truncateRunes(q, MaxCaseDiffQueryLen),
		}
		if b.Passed && !c.Passed {
			diff.NewlyFailed.Total++
			if len(diff.NewlyFailed.Cases) < MaxCaseDiffItems {
				diff.NewlyFailed.Cases = append(diff.NewlyFailed.Cases, item)
			}
		} else if !b.Passed && c.Passed {
			diff.NewlyPassed.Total++
			if len(diff.NewlyPassed.Cases) < MaxCaseDiffItems {
				diff.NewlyPassed.Cases = append(diff.NewlyPassed.Cases, item)
			}
		}
	}
	return diff
}

// AttachCaseDiff writes newly_failed and newly_passed into a CompareSummaries map.
func AttachCaseDiff(comp map[string]any, diff CaseDiff) {
	if comp == nil {
		return
	}
	comp["newly_failed"] = diff.NewlyFailed
	comp["newly_passed"] = diff.NewlyPassed
}

// DiffRuns loads results for two runs sharing datasetVersionID and returns their CaseDiff.
func DiffRuns(ctx context.Context, q *db.Queries, baselineRunID, currentRunID, datasetVersionID uuid.UUID) (CaseDiff, error) {
	empty := CaseDiff{
		NewlyFailed: CaseDiffBucket{Cases: []CaseDiffItem{}},
		NewlyPassed: CaseDiffBucket{Cases: []CaseDiffItem{}},
	}
	if q == nil {
		return empty, nil
	}
	baseRows, err := q.ListEvalRunResults(ctx, db.ListEvalRunResultsParams{
		RunID: baselineRunID, Limit: MaxRowsPerVersion, Offset: 0,
	})
	if err != nil {
		return empty, err
	}
	curRows, err := q.ListEvalRunResults(ctx, db.ListEvalRunResultsParams{
		RunID: currentRunID, Limit: MaxRowsPerVersion, Offset: 0,
	})
	if err != nil {
		return empty, err
	}
	queriesByRow := map[uuid.UUID]string{}
	if datasetVersionID != uuid.Nil {
		if dsRows, rerr := q.ListEvalDatasetRowsAll(ctx, datasetVersionID); rerr == nil {
			for _, dr := range dsRows {
				queriesByRow[dr.ID] = extractInputQuery(dr.Input)
			}
		}
	}
	toOutcomes := func(rows []db.GratiaEvalRunResult) []CaseOutcome {
		out := make([]CaseOutcome, 0, len(rows))
		for _, r := range rows {
			out = append(out, CaseOutcome{
				RowID:  r.RowID.String(),
				Passed: r.Passed,
				Query:  queriesByRow[r.RowID],
			})
		}
		return out
	}
	return DiffCases(toOutcomes(baseRows), toOutcomes(curRows)), nil
}

func extractInputQuery(raw []byte) string {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	for _, k := range []string{"query", "prompt", "question"} {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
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
