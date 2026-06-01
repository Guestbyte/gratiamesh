package knowledgesvc

import (
	"testing"

	"github.com/google/uuid"
)

func TestEffectiveKnowledgeStatus(t *testing.T) {
	tests := []struct {
		total, ready, errCount int64
		want                   string
	}{
		{0, 0, 0, "pending"},
		{3, 3, 0, "ready"},
		{3, 2, 0, "ready"},
		{2, 0, 2, "error"},
		{2, 0, 0, "embedding"},
	}
	for _, tc := range tests {
		got := EffectiveKnowledgeStatus(tc.total, tc.ready, tc.errCount)
		if got != tc.want {
			t.Errorf("EffectiveKnowledgeStatus(%d,%d,%d)=%q want %q",
				tc.total, tc.ready, tc.errCount, got, tc.want)
		}
	}
}

func TestApplyEmbeddingCoverageStatus_nonReadyUnchanged(t *testing.T) {
	got, degraded := ApplyEmbeddingCoverageStatus(nil, nil, uuid.Nil, "embedding")
	if got != "embedding" || degraded {
		t.Fatalf("non-ready status unchanged: got %q degraded=%v", got, degraded)
	}
}
