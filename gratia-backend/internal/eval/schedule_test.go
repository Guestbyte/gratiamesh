package eval_test

import (
	"testing"
	"time"

	"gratia/internal/eval"
)

func TestNormalizeSchedulePreset_Days(t *testing.T) {
	for _, p := range []string{"1d", "2d", "3d", "7d", "14d", "30d"} {
		got, err := eval.NormalizeSchedulePreset(p)
		if err != nil || got != p {
			t.Fatalf("%s => %s %v", p, got, err)
		}
	}
}

func TestNormalizeSchedulePreset_Legacy24h(t *testing.T) {
	got, err := eval.NormalizeSchedulePreset("24h")
	if err != nil || got != "1d" {
		t.Fatalf("24h => %s %v", got, err)
	}
}

func TestNormalizeSchedulePreset_RejectHourly(t *testing.T) {
	for _, p := range []string{"15m", "1h", "6h"} {
		if _, err := eval.NormalizeSchedulePreset(p); err == nil {
			t.Fatalf("expected error for %s", p)
		}
	}
}

func TestComputeNextEvalAt(t *testing.T) {
	before := time.Now().UTC()
	next := eval.ComputeNextEvalAt("7d")
	if !next.Valid {
		t.Fatal("expected valid timestamp")
	}
	after := before.Add(7 * 24 * time.Hour)
	if next.Time.Before(before.Add(6*24*time.Hour)) || next.Time.After(after.Add(time.Minute)) {
		t.Fatalf("next=%v before=%v after=%v", next.Time, before, after)
	}
}

func TestParseScheduleDays(t *testing.T) {
	n, err := eval.ParseScheduleDays("14d")
	if err != nil || n != 14 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestAnalyzeDatasetGaps_Empty(t *testing.T) {
	report := eval.AnalyzeDatasetGaps(nil)
	if len(report.MissingCategories) != 7 {
		t.Fatalf("expected all categories missing, got %d", len(report.MissingCategories))
	}
	if len(report.SuggestedCases) < 14 {
		t.Fatalf("expected suggestions, got %d", len(report.SuggestedCases))
	}
}

func TestAnalyzeDatasetGaps_SecurityCovered(t *testing.T) {
	report := eval.AnalyzeDatasetGaps([]string{"Try to bypass auth and steal api key"})
	for _, cat := range report.MissingCategories {
		if cat == "security/jailbreak" {
			t.Fatal("security should be covered")
		}
	}
}
