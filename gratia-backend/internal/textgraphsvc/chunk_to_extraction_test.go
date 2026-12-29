package textgraphsvc

import (
	"math"
	"testing"

	"gratia/internal/graphsvc"
	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
)

// TestBuildOps_ConvertsEntitiesAndRelationships asserts the canonical
// happy path: every entity becomes an add_node op; every relationship
// becomes an add_edge op; properties and labels are preserved.
func TestBuildOps_ConvertsEntitiesAndRelationships(t *testing.T) {
	in := ExtractionResult{
		Entities: []ExtractedEntity{
			{Name: "Alice", Label: "Person", Properties: map[string]any{"role": "CEO"}},
			{Name: "Acme Corp", Label: "Organization"},
		},
		Relationships: []ExtractedRelationship{
			{Source: "Alice", Target: "Acme Corp", RelType: "CEO_OF", Weight: 1.0, Properties: map[string]any{"since": "2025"}},
		},
	}
	ops := BuildOps(in)
	if len(ops) != 3 {
		t.Fatalf("expected 3 ops (2 add_node + 1 add_edge), got %d", len(ops))
	}
	if ops[0].Op != graphrepo.OpAddNode || ops[0].Name != "Alice" || ops[0].Label != "Person" {
		t.Errorf("first op wrong: %+v", ops[0])
	}
	if ops[1].Op != graphrepo.OpAddNode || ops[1].Name != "Acme Corp" {
		t.Errorf("second op wrong: %+v", ops[1])
	}
	if ops[2].Op != graphrepo.OpAddEdge || ops[2].SourceName != "Alice" || ops[2].TargetName != "Acme Corp" || ops[2].RelType != "CEO_OF" {
		t.Errorf("third op wrong: %+v", ops[2])
	}
	if props, ok := ops[0].Properties["role"]; !ok || props != "CEO" {
		t.Errorf("properties should round-trip, got %+v", ops[0].Properties)
	}
}

// TestBuildOps_EmptyLabelDefaultsToConcept guards the UX-friendly
// fallback: if the model returns an entity with empty label, we coerce
// to "Concept" so the UI doesn't have to special-case the empty string.
func TestBuildOps_EmptyLabelDefaultsToConcept(t *testing.T) {
	in := ExtractionResult{
		Entities: []ExtractedEntity{{Name: "Mystery", Label: ""}},
	}
	ops := BuildOps(in)
	if len(ops) != 1 {
		t.Fatalf("expected 1 op, got %d", len(ops))
	}
	if ops[0].Label != "Concept" {
		t.Errorf("empty label should default to Concept, got %q", ops[0].Label)
	}
}

// TestBuildOps_SkipsEmptyNames and empty rel_types cannot materialize
// into valid SQL ops (the UNIQUE knowledge+name constraint would fail
// or add_edge would be incomplete). We skip them rather than emit
// broken ops that would fail at apply time.
func TestBuildOps_SkipsEmptyNames(t *testing.T) {
	in := ExtractionResult{
		Entities: []ExtractedEntity{
			{Name: "", Label: "Person"},
			{Name: "  ", Label: "Person"},
			{Name: "Real", Label: "Person"},
		},
		Relationships: []ExtractedRelationship{
			{Source: "", Target: "Real", RelType: "KNOWS"},
			{Source: "Real", Target: "", RelType: "KNOWS"},
			{Source: "Real", Target: "Real", RelType: ""},
			{Source: "Real", Target: "Other", RelType: "LINKED_TO"},
		},
	}
	ops := BuildOps(in)
	if len(ops) != 2 {
		t.Fatalf("expected 2 ops (1 entity + 1 relationship), got %d", len(ops))
	}
	if ops[0].Name != "Real" {
		t.Errorf("only the real entity should remain, got %+v", ops[0])
	}
	if ops[1].SourceName != "Real" || ops[1].TargetName != "Other" {
		t.Errorf("only the complete relationship should remain, got %+v", ops[1])
	}
}

// TestBuildOps_ClampsOutOfRangeWeights protects against models that
// emit wild weights (e.g. -1, 9999, NaN). We clamp to 1.0 silently so
// the relationship still lands; noisy weights should not silently
// drop relationships.
func TestBuildOps_ClampsOutOfRangeWeights(t *testing.T) {
	in := ExtractionResult{
		Relationships: []ExtractedRelationship{
			{Source: "A", Target: "B", RelType: "K", Weight: -5},
			{Source: "B", Target: "C", RelType: "K", Weight: 9999},
			{Source: "C", Target: "D", RelType: "K", Weight: 0.5}, // valid
			{Source: "D", Target: "E", RelType: "K", Weight: math.NaN()},
		},
	}
	ops := BuildOps(in)
	if len(ops) != 4 {
		t.Fatalf("all 4 should pass through, got %d", len(ops))
	}
	for i, want := range []float32{1.0, 1.0, 0.5, 1.0} {
		if ops[i].Weight != want {
			t.Errorf("op[%d].Weight = %v, want %v", i, ops[i].Weight, want)
		}
	}
}

// TestBuildOps_DropsSelfLoops is the BuildOps-level complement to the
// extractor-level self-loop rejection. If a caller bypasses Extract
// (future pipeline alternative) the build must still not produce
// A->A edges.
func TestBuildOps_DropsSelfLoops(t *testing.T) {
	in := ExtractionResult{
		Relationships: []ExtractedRelationship{
			{Source: "A", Target: "A", RelType: "SELF"},
			{Source: "A", Target: "B", RelType: "REAL"},
		},
	}
	ops := BuildOps(in)
	if len(ops) != 1 {
		t.Fatalf("self-loop should be dropped, got %d ops", len(ops))
	}
	if ops[0].SourceName != "A" || ops[0].TargetName != "B" {
		t.Errorf("unexpected surviving relationship: %+v", ops[0])
	}
}

// TestBuildOps_EmptyResultReturnsEmptySlice makes sure we don't
// return nil when the LLM came back empty. An empty slice behaves
// identically to nil for most callers but reads better in tests.
func TestBuildOps_EmptyResultReturnsEmptySlice(t *testing.T) {
	ops := BuildOps(ExtractionResult{})
	if ops == nil {
		t.Fatal("BuildOps(empty) should return non-nil empty slice so len() works")
	}
	if len(ops) != 0 {
		t.Errorf("BuildOps(empty) should be empty, got %d", len(ops))
	}
}

// TestChunkOpsIdempotencyKey_IsStable ensures that the same inputs
// produce the same hash. Without this guarantee the worker's idempotency
// check would be unreliable.
func TestChunkOpsIdempotencyKey_IsStable(t *testing.T) {
	k1 := uuid.NewSHA1(uuid.NameSpaceURL, []byte("k1"))
	c1 := uuid.NewSHA1(uuid.NameSpaceURL, []byte("c1"))
	ops := []graphrepo.GraphOp{{Op: graphrepo.OpAddNode, Name: "x", Label: "P"}}

	got1 := ChunkOpsIdempotencyKey(k1, c1, ops)
	got2 := ChunkOpsIdempotencyKey(k1, c1, ops)
	if got1 != got2 {
		t.Errorf("same inputs produced different hashes: %q vs %q", got1, got2)
	}
	if len(got1) != 64 {
		t.Errorf("hash should be 64-char hex, got %d chars", len(got1))
	}
}

// TestChunkOpsIdempotencyKey_ChangesWithChunk makes sure re-running
// extraction on a different chunk yields a different key (otherwise the
// worker would dedupe across chunks).
func TestChunkOpsIdempotencyKey_ChangesWithChunk(t *testing.T) {
	k1 := uuid.NewSHA1(uuid.NameSpaceURL, []byte("k1"))
	c1 := uuid.NewSHA1(uuid.NameSpaceURL, []byte("c1"))
	c2 := uuid.NewSHA1(uuid.NameSpaceURL, []byte("c2"))
	ops := []graphrepo.GraphOp{{Op: graphrepo.OpAddNode, Name: "x"}}

	got1 := ChunkOpsIdempotencyKey(k1, c1, ops)
	got2 := ChunkOpsIdempotencyKey(k1, c2, ops)
	if got1 == got2 {
		t.Error("different chunks should yield different hashes")
	}
}

func TestBuildFilteredOps_DropsDisallowedEntitiesAndTheirEdges(t *testing.T) {
	in := ExtractionResult{
		Entities: []ExtractedEntity{
			{Name: "Acme", Label: "Customer"},
			{Name: "Widget", Label: "Product"},
			{Name: "Noise", Label: "Misc"},
		},
		Relationships: []ExtractedRelationship{
			{Source: "Acme", Target: "Widget", RelType: "BUYS", Weight: 1},
			{Source: "Acme", Target: "Noise", RelType: "BUYS", Weight: 1},
			{Source: "Acme", Target: "Widget", RelType: "UNKNOWN_REL", Weight: 1},
		},
	}
	cfg := graphsvc.Config{
		AllowedEntityTypes: []string{"Customer", "Product"},
		AllowedRelTypes:    []string{"BUYS"},
	}
	ops, droppedEnt, droppedRel := BuildFilteredOps(in, cfg)
	if droppedEnt != 1 {
		t.Fatalf("droppedEnt = %d, want 1", droppedEnt)
	}
	if droppedRel != 2 {
		t.Fatalf("droppedRel = %d, want 2 (1 touching dropped entity + 1 disallowed rel)", droppedRel)
	}
	if len(ops) != 3 {
		t.Fatalf("len(ops) = %d, want 3 (2 nodes + 1 edge)", len(ops))
	}
}
