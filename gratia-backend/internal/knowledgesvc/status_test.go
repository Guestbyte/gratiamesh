package knowledgesvc

import (
	"testing"

	"github.com/google/uuid"
)

func TestEffectiveKnowledgeStatus(t *testing.T) {
	tests := []struct {
		total, ready, errCount, skipped int64
		want                            string
	}{
		{0, 0, 0, 0, "pending"},
		{3, 3, 0, 0, "ready"},
		{3, 2, 0, 0, "ready"},
		{2, 0, 2, 0, "error"},
		{2, 0, 0, 0, "embedding"},
		{3, 2, 0, 1, "ready"},
		{2, 0, 0, 2, "ready"},
		{2, 0, 1, 1, "error"},
	}
	for _, tc := range tests {
		got := EffectiveKnowledgeStatus(tc.total, tc.ready, tc.errCount, tc.skipped)
		if got != tc.want {
			t.Errorf("EffectiveKnowledgeStatus(%d,%d,%d,%d)=%q want %q",
				tc.total, tc.ready, tc.errCount, tc.skipped, got, tc.want)
		}
	}
}

func TestApplyEmbeddingCoverageStatus_nonReadyUnchanged(t *testing.T) {
	got, degraded := ApplyEmbeddingCoverageStatus(nil, nil, uuid.Nil, "embedding")
	if got != "embedding" || degraded {
		t.Fatalf("non-ready status unchanged: got %q degraded=%v", got, degraded)
	}
}

func TestShouldEnqueueDiscoverAfterStatus(t *testing.T) {
	cases := []struct {
		status, prev string
		want         bool
	}{
		{"ready", "embedding", true},
		{"ready", "ready", false},
		{"degraded", "embedding", false},
		{"degraded", "ready", false},
		{"error", "embedding", false},
	}
	for _, tc := range cases {
		got := ShouldEnqueueDiscoverAfterStatus(tc.status, tc.prev)
		if got != tc.want {
			t.Fatalf("status=%s prev=%s: got %v want %v", tc.status, tc.prev, got, tc.want)
		}
	}
}
