package retention

import (
	"testing"
	"time"
)

func TestCutoffKeepForever(t *testing.T) {
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	if _, ok := Cutoff(now, 0); ok {
		t.Fatal("0 days must keep")
	}
	if _, ok := Cutoff(now, -4); ok {
		t.Fatal("negative days must keep")
	}
}

func TestCutoffFixedClock(t *testing.T) {
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	got, ok := Cutoff(now, 30)
	if !ok {
		t.Fatal("expected cutoff")
	}
	want := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestClampDays(t *testing.T) {
	if got := ClampDays(3651); got != MaxDays {
		t.Fatalf("got %d", got)
	}
}
