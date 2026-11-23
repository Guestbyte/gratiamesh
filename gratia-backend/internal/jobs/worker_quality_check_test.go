package jobs

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"gratia/internal/db"
)

// newEvalDP builds a GratiaDataProduct with no linked knowledge so evaluate()
// does not hit the database (asOf = now).
func newEvalDP(qualityRules string) db.GratiaDataProduct {
	return db.GratiaDataProduct{
		ID:           uuid.New(),
		Name:         "test-dp",
		DisplayName:  "Test DP",
		Status:       "production",
		Kind:         "dataset",
		QualityRules: []byte(qualityRules),
	}
}

func TestEvaluateNoRules(t *testing.T) {
	w := &qualityCheckWorker{}
	status, detail, err := w.evaluate(context.Background(), newEvalDP(`[]`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "unknown" {
		t.Fatalf("expected unknown, got %q", status)
	}
	if detail == "" {
		t.Fatal("expected non-empty detail")
	}
}

func TestEvaluateFreshnessPass(t *testing.T) {
	// asOf = now (no knowledge link), freshness max_age 24h -> age ~0 -> pass
	rules, _ := json.Marshal([]any{
		map[string]any{"id": "r1", "type": "freshness", "enabled": true, "config": map[string]any{"max_age_hours": 24}, "on_violation": "fail"},
	})
	w := &qualityCheckWorker{}
	status, _, err := w.evaluate(context.Background(), newEvalDP(string(rules)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "passed" {
		t.Fatalf("expected passed, got %q", status)
	}
}

func TestEvaluateFreshnessFailed(t *testing.T) {
	// impossible freshness: max_age 0.001h, asOf=now => age >> limit
	rules, _ := json.Marshal([]any{
		map[string]any{"id": "r1", "type": "freshness", "enabled": true, "config": map[string]any{"max_age_hours": 0.001}, "on_violation": "fail"},
	})
	w := &qualityCheckWorker{}
	status, detail, err := w.evaluate(context.Background(), newEvalDP(string(rules)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "failed" {
		t.Fatalf("expected failed, got %q (%s)", status, detail)
	}
}

func TestEvaluateFreshnessDegradedWarn(t *testing.T) {
	// violation but on_violation=warn (default) => degraded, not failed
	rules, _ := json.Marshal([]any{
		map[string]any{"id": "r1", "type": "freshness", "enabled": true, "config": map[string]any{"max_age_hours": 0.001}, "on_violation": "warn"},
	})
	w := &qualityCheckWorker{}
	status, _, err := w.evaluate(context.Background(), newEvalDP(string(rules)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "degraded" {
		t.Fatalf("expected degraded, got %q", status)
	}
}

func TestEvaluateDisabledRuleIgnored(t *testing.T) {
	rules, _ := json.Marshal([]any{
		map[string]any{"id": "r1", "type": "freshness", "enabled": false, "config": map[string]any{"max_age_hours": 0.001}, "on_violation": "fail"},
	})
	w := &qualityCheckWorker{}
	status, _, err := w.evaluate(context.Background(), newEvalDP(string(rules)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "passed" {
		t.Fatalf("expected passed, got %q", status)
	}
}

func TestJoinViolations(t *testing.T) {
	if joinViolations(nil) != "" {
		t.Fatal("nil should be empty")
	}
	if joinViolations([]string{"a"}) != "a" {
		t.Fatal("single violation mismatch")
	}
	if joinViolations([]string{"a", "b"}) != "a; b" {
		t.Fatal("multi violation mismatch")
	}
}

func TestFormatDur(t *testing.T) {
	if formatDur(time.Hour) != "1.0h" {
		t.Fatalf("unexpected hour format: %s", formatDur(time.Hour))
	}
	if formatDur(48*time.Hour) != "2.0d" {
		t.Fatalf("unexpected day format: %s", formatDur(48*time.Hour))
	}
}
