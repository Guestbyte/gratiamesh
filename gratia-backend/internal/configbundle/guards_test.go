package configbundle

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestCheckImportGuards_MergeAllowsUpdates(t *testing.T) {
	plan := &ImportPlan{
		Update: []Change{{Action: ActionUpdate, ResourceType: "agents", ResourceID: "a"}},
	}
	err := CheckImportGuards(plan, ImportOptions{Strategy: StrategyMerge}, time.Time{})
	if err != nil {
		t.Fatalf("merge should allow updates: %v", err)
	}
}

func TestCheckImportGuards_FailOnConflict(t *testing.T) {
	plan := &ImportPlan{
		Update: []Change{
			{Action: ActionUpdate, ResourceType: "agents", ResourceID: "a"},
			{Action: ActionUpdate, ResourceType: "tools", ResourceID: "t"},
		},
		Create: []Change{{Action: ActionCreate, ResourceType: "llms", ResourceID: "l"}},
	}
	err := CheckImportGuards(plan, ImportOptions{Strategy: StrategyFailOnConflict}, time.Time{})
	if !errors.Is(err, ErrImportConflict) {
		t.Fatalf("expected ErrImportConflict, got %v", err)
	}
}

func TestCheckImportGuards_FailOnConflictNoUpdates(t *testing.T) {
	plan := &ImportPlan{
		Create: []Change{{Action: ActionCreate, ResourceType: "agents", ResourceID: "a"}},
	}
	err := CheckImportGuards(plan, ImportOptions{Strategy: StrategyFailOnConflict}, time.Time{})
	if err != nil {
		t.Fatalf("create-only should pass: %v", err)
	}
}

func TestCheckImportGuards_IfUnmodifiedSinceFresh(t *testing.T) {
	since := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	wm := since.Add(-time.Hour)
	err := CheckImportGuards(&ImportPlan{}, ImportOptions{
		Strategy:          StrategyMerge,
		IfUnmodifiedSince: &since,
	}, wm)
	if err != nil {
		t.Fatalf("fresh watermark: %v", err)
	}
}

func TestCheckImportGuards_IfUnmodifiedSinceStale(t *testing.T) {
	since := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	wm := since.Add(time.Minute)
	err := CheckImportGuards(&ImportPlan{}, ImportOptions{
		Strategy:          StrategyMerge,
		IfUnmodifiedSince: &since,
	}, wm)
	if !errors.Is(err, ErrImportPrecondition) {
		t.Fatalf("expected ErrImportPrecondition, got %v", err)
	}
}

func TestCheckImportGuards_UnsupportedStrategyInRunImport(t *testing.T) {
	// Empty strategy defaults to merge in CheckImportGuards path; RunImport validates earlier.
	err := CheckImportGuards(&ImportPlan{Update: []Change{{}}}, ImportOptions{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStrategyConstants(t *testing.T) {
	if StrategyMerge != "merge" || StrategyFailOnConflict != "fail_on_conflict" {
		t.Fatal(StrategyMerge, StrategyFailOnConflict)
	}
}

func TestErrImportSentinels(t *testing.T) {
	err := fmt.Errorf("%w (%d existing)", ErrImportConflict, 3)
	if !errors.Is(err, ErrImportConflict) {
		t.Fatal("wrap conflict")
	}
	err2 := fmt.Errorf("%w (watermark)", ErrImportPrecondition)
	if !errors.Is(err2, ErrImportPrecondition) {
		t.Fatal("wrap precondition")
	}
}
