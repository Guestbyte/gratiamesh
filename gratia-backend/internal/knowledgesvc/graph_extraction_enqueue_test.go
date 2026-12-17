package knowledgesvc

import "testing"

func TestMaxExtractEntitiesPendingPositive(t *testing.T) {
	if MaxExtractEntitiesPending <= 0 || MaxExtractEntitiesPending > 10_000 {
		t.Fatalf("MaxExtractEntitiesPending=%d out of sane range", MaxExtractEntitiesPending)
	}
}
