package knowledgesvc

import (
	"testing"
	"time"
)

func TestValidateSyncScheduleAgainstLastIndex(t *testing.T) {
	if err := ValidateSyncScheduleAgainstLastIndex("15m", 0); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSyncScheduleAgainstLastIndex("2m", 180); err == nil {
		t.Fatal("expected error when schedule shorter than last index")
	}
	if err := ValidateSyncScheduleAgainstLastIndex("15m", 180); err != nil {
		t.Fatalf("15m should allow 180s last index: %v", err)
	}
}

func TestMinSyncSchedulePreset(t *testing.T) {
	if got := MinSyncSchedulePreset(180); got != "15m" {
		t.Fatalf("got %q want 15m", got)
	}
	if got := MinSyncSchedulePreset(30); got != "2m" {
		t.Fatalf("got %q want 2m", got)
	}
}

func TestComputeNextSyncAtAfterIndex(t *testing.T) {
	next := ComputeNextSyncAtAfterIndex("2m", 600)
	if !next.Valid {
		t.Fatal("expected valid next sync")
	}
	if time.Until(next.Time) < 590*time.Second {
		t.Fatalf("next sync too soon: %v", time.Until(next.Time))
	}
}
