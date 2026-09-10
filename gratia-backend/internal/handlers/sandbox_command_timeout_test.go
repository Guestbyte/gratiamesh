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
		{120, 120},
		{121, 120},
		{3600, 120},
		{7200, 120},
	}
	for _, tc := range tests {
		if got := normalizeExecutionTimeoutSec(tc.in); got != tc.want {
			t.Fatalf("normalizeExecutionTimeoutSec(%d) = %d want %d", tc.in, got, tc.want)
		}
	}
}
