package knowledgesvc

import "testing"

func TestMaxExtractEntitiesPendingCeiling(t *testing.T) {
	// Contract: one-queue pending ceiling (not a deferred second lane).
	if MaxExtractEntitiesPending != 200 {
		t.Fatalf("MaxExtractEntitiesPending=%d want 200", MaxExtractEntitiesPending)
	}
}

func TestExtractEntitiesJobKindConstant(t *testing.T) {
	if extractEntitiesJobKind != "ExtractEntitiesJob" {
		t.Fatalf("kind=%q", extractEntitiesJobKind)
	}
}
