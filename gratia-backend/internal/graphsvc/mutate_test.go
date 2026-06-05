package graphsvc

import (
	"testing"

	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
)

func TestMakeMutationIdempotencyKey_stable(t *testing.T) {
	agentID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	runID := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	ops := []graphrepo.GraphOp{{Op: graphrepo.OpAddNode, Name: "Alice", Label: "Person"}}
	k1 := MakeMutationIdempotencyKey(agentID, runID, ops)
	k2 := MakeMutationIdempotencyKey(agentID, runID, ops)
	if k1 != k2 || k1 == "" {
		t.Fatalf("expected stable key, got %q vs %q", k1, k2)
	}
}

func TestMakeMutationIdempotencyKey_diffOps(t *testing.T) {
	agentID := uuid.New()
	runID := uuid.New()
	k1 := MakeMutationIdempotencyKey(agentID, runID, []graphrepo.GraphOp{{Op: graphrepo.OpAddNode, Name: "A"}})
	k2 := MakeMutationIdempotencyKey(agentID, runID, []graphrepo.GraphOp{{Op: graphrepo.OpAddNode, Name: "B"}})
	if k1 == k2 {
		t.Fatal("expected different keys for different ops")
	}
}
