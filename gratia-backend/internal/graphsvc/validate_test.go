package graphsvc

import (
	"testing"

	"gratia/internal/repository/graphrepo"
)

func TestValidateOps_addNode_ok(t *testing.T) {
	cfg := Config{MaxTraversalDepth: 5}
	ops := []graphrepo.GraphOp{{Op: graphrepo.OpAddNode, Name: "Alice", Label: "Person"}}
	if err := ValidateOps(ops, cfg); err != nil {
		t.Fatalf("expected valid ops, got %v", err)
	}
}

func TestValidateOps_batchTooLarge(t *testing.T) {
	cfg := Config{MaxTraversalDepth: 5}
	ops := make([]graphrepo.GraphOp, 21)
	for i := range ops {
		ops[i] = graphrepo.GraphOp{Op: graphrepo.OpAddNode, Name: "n", Label: "E"}
	}
	if err := ValidateOps(ops, cfg); err != ErrBatchTooLarge {
		t.Fatalf("got %v", err)
	}
}

func TestValidateOps_relTypeDenied(t *testing.T) {
	cfg := Config{AllowedRelTypes: []string{"knows"}}
	ops := []graphrepo.GraphOp{{
		Op:           graphrepo.OpAddEdge,
		RelType:      "works_at",
		SourceName:   "a",
		TargetName:   "b",
	}}
	if err := ValidateOps(ops, cfg); err == nil {
		t.Fatal("expected rel type denial")
	}
}

func TestIsPermanent(t *testing.T) {
	if !IsPermanent(ErrPermanent) {
		t.Fatal("expected ErrPermanent to be permanent")
	}
}
