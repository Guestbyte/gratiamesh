package handlers

import "testing"

func TestNormalizeExecutionTimeoutSec(t *testing.T) {
	tests := []struct {
		in   int
		want int32
	}{
		{0, 60},
		{-1, 60},
		{30, 30},
		{60, 60},
		{3600, 3600},
		{7200, 3600},
	}
	for _, tc := range tests {
		if got := normalizeExecutionTimeoutSec(tc.in); got != tc.want {
			t.Fatalf("normalizeExecutionTimeoutSec(%d) = %d want %d", tc.in, got, tc.want)
		}
	}
}
