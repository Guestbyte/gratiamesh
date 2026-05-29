package knowledgesvc

import (
	"testing"
	"time"
)

func TestComputeNextSyncAt(t *testing.T) {
	tests := []struct {
		schedule string
		valid    bool
		minDur   time.Duration
		maxDur   time.Duration
	}{
		{"", false, 0, 0},
		{"manual", false, 0, 0},
		{"2m", true, time.Minute + 30*time.Second, 3 * time.Minute},
		{"15m", true, 14 * time.Minute, 16 * time.Minute},
		{"1h", true, 59 * time.Minute, 61 * time.Minute},
		{"6h", true, 5*time.Hour + 59*time.Minute, 6*time.Hour + time.Minute},
		{"24h", true, 23*time.Hour + 59*time.Minute, 25 * time.Hour},
	}
	for _, tc := range tests {
		got := ComputeNextSyncAt(tc.schedule)
		if tc.valid != got.Valid {
			t.Fatalf("schedule %q: valid=%v want %v", tc.schedule, got.Valid, tc.valid)
		}
		if !tc.valid {
			continue
		}
		delta := time.Until(got.Time)
		if delta < tc.minDur || delta > tc.maxDur {
			t.Fatalf("schedule %q: next in %v, want between %v and %v", tc.schedule, delta, tc.minDur, tc.maxDur)
		}
	}
}
