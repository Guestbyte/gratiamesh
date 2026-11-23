package retrieval

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestPrecisionAtK_NoExpectedsReturnsZero(t *testing.T) {
	docs := []*schema.Document{{ID: "a"}, {ID: "b"}}
	got := PrecisionAtK(docs, map[string]struct{}{}, 2)
	if got != 0 {
		t.Fatalf("expected 0 when no ground truth, got %f", got)
	}
}

func TestPrecisionAtK_EmptyDocsReturnsZero(t *testing.T) {
	got := PrecisionAtK(nil, map[string]struct{}{"a": {}}, 2)
	if got != 0 {
		t.Fatalf("expected 0 when no docs, got %f", got)
	}
}

func TestPrecisionAtK_TopK(t *testing.T) {
	docs := []*schema.Document{
		{ID: "a"}, // hit
		{ID: "b"},
		{ID: "c"}, // hit
		{ID: "d"},
	}
	expected := map[string]struct{}{"a": {}, "c": {}}

	if got := PrecisionAtK(docs, expected, 1); got != 1.0 {
		t.Errorf("p@1 expected 1.0, got %f", got)
	}
	if got := PrecisionAtK(docs, expected, 2); got != 0.5 {
		t.Errorf("p@2 expected 0.5, got %f", got)
	}
	if got := PrecisionAtK(docs, expected, 4); got != 0.5 {
		t.Errorf("p@4 expected 0.5, got %f", got)
	}
	// k > len(docs) is clamped to len(docs)
	if got := PrecisionAtK(docs, expected, 99); got != 0.5 {
		t.Errorf("p@99 expected 0.5, got %f", got)
	}
}

func TestNormalizeGroundTruthTokens(t *testing.T) {
	got := NormalizeGroundTruthTokens("a b c a")
	if len(got) != 3 {
		t.Fatalf("expected 3 unique tokens, got %d", len(got))
	}
	for _, id := range []string{"a", "b", "c"} {
		if _, ok := got[id]; !ok {
			t.Errorf("missing %q in normalized set", id)
		}
	}
}

func TestContainsAnyGroundTruth_AnnotatesOnlyHits(t *testing.T) {
	docs := []*schema.Document{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	expected := map[string]struct{}{"a": {}, "c": {}}
	docs = ContainsAnyGroundTruth(docs, expected)
	if _, ok := docs[0].MetaData["ground_truth"]; !ok {
		t.Errorf("doc a should be marked")
	}
	if _, ok := docs[1].MetaData["ground_truth"]; ok {
		t.Errorf("doc b should NOT be marked")
	}
	if _, ok := docs[2].MetaData["ground_truth"]; !ok {
		t.Errorf("doc c should be marked")
	}
}

func TestContainsAnyGroundTruth_NoExpectedsIsNoop(t *testing.T) {
	docs := []*schema.Document{{ID: "a", MetaData: map[string]any{"score": 0.5}}}
	docs = ContainsAnyGroundTruth(docs, map[string]struct{}{})
	if _, ok := docs[0].MetaData["ground_truth"]; ok {
		t.Errorf("doc should not have ground_truth annotation when no expected set")
	}
	if v, ok := docs[0].MetaData["score"]; !ok || v.(float64) != 0.5 {
		t.Errorf("existing metadata must be preserved")
	}
}
