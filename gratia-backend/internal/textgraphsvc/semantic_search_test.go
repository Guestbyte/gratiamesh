package textgraphsvc

import (
	"context"
	"errors"
	"math"
	"testing"
)

// stubEmbedder returns a fixed vector and records the queries it
// received. Used by SemanticSearch tests.
type stubEmbedder struct {
	out []float32
	// errIf non-nil, returned from every Embed call (regardless of input).
	err error
	// queries records every input the embedder saw (test visibility).
	queries []string
	// calls counts the Embed invocations so tests can assert on retry shape.
	calls int
}

func (s *stubEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	s.calls++
	s.queries = append(s.queries, text)
	if s.err != nil {
		return nil, s.err
	}
	out := make([]float32, len(s.out))
	copy(out, s.out)
	return out, nil
}

// TestCosineTopK_OrdersByDescendingScore feeds a known query against
// three rows with hand-crafted embeddings so the ranking is fully
// predictable. This is the headline correctness check for the
// semantic branch.
func TestCosineTopK_OrdersByDescendingScore(t *testing.T) {
	query := []float32{1, 0, 0}
	rows := []SearchInput{
		{NodeID: "n1", Name: "exact", Embedding: []float32{1, 0, 0}},  // cosine = 1
		{NodeID: "n2", Name: "orth", Embedding: []float32{0, 1, 0}},   // cosine = 0
		{NodeID: "n3", Name: "opp", Embedding: []float32{-1, 0, 0}},   // cosine = -1
		{NodeID: "n4", Name: "half", Embedding: []float32{0.5, 0, 0}}, // cosine = 1
	}
	out := CosineTopK(query, rows, 10)
	if len(out) != 4 {
		t.Fatalf("expected 4 results, got %d", len(out))
	}
	// The query vector and the half-vector are exactly parallel so
	// cosine = 1 for both; the test just needs n4 to be in the top,
	// not strictly equal — the second one wins by stability of order.
	if out[0].NodeID != "n1" {
		t.Errorf("top result should be 'exact', got %s", out[0].NodeID)
	}
	if out[0].Score < 0.99 {
		t.Errorf("top cosine should be ~1, got %v", out[0].Score)
	}
	if out[len(out)-1].NodeID != "n3" {
		t.Errorf("bottom result should be the opposite one, got %s", out[len(out)-1].NodeID)
	}
	if out[len(out)-1].Score > -0.99 {
		t.Errorf("bottom cosine should be ~-1, got %v", out[len(out)-1].Score)
	}
}

// TestCosineTopK_SkipsEmptyEmbeddings guards against division-by-zero
// on rows that arrived with the empty embedding slice (the worker
// logs a metric instead of panicking for these in production).
func TestCosineTopK_SkipsEmptyEmbeddings(t *testing.T) {
	query := []float32{1, 0, 0}
	rows := []SearchInput{
		{NodeID: "ok", Embedding: []float32{1, 0, 0}},
		{NodeID: "empty", Embedding: nil},
		{NodeID: "zero", Embedding: []float32{0, 0, 0}},
		{NodeID: "again", Embedding: []float32{0.7, 0, 0}},
	}
	out := CosineTopK(query, rows, 10)
	if len(out) != 2 {
		t.Fatalf("expected 2 results (empty + zero skipped), got %d", len(out))
	}
	for _, r := range out {
		if r.NodeID == "empty" || r.NodeID == "zero" {
			t.Errorf("empty/zero embedding should be skipped, got %s", r.NodeID)
		}
	}
}

// TestCosineTopK_DropsDimMismatchedRows keeps the dimension contract.
// We log a metric in production (covered by T4.3 worker), but here
// we just verify the drop behavior — no panic, no contamination of
// the result set.
func TestCosineTopK_DropsDimMismatchedRows(t *testing.T) {
	query := []float32{1, 0, 0}
	rows := []SearchInput{
		{NodeID: "ok1", Embedding: []float32{1, 0, 0}},
		{NodeID: "dim2", Embedding: []float32{1, 0}}, // wrong dim
		{NodeID: "ok2", Embedding: []float32{0, 1, 0}},
	}
	out := CosineTopK(query, rows, 10)
	if len(out) != 2 {
		t.Fatalf("expected 2 results (dim2 dropped), got %d", len(out))
	}
	for _, r := range out {
		if r.NodeID == "dim2" {
			t.Errorf("dim-mismatched row should be skipped, got %s", r.NodeID)
		}
	}
}

// TestRRFMerge_BothBranchesContribute locks in the basic fusion shape:
// items in both branches end up with combined scores higher than items
// present in only one branch. We use a small synthetic ranking so the
// exact scores are predictable.
func TestRRFMerge_BothBranchesContribute(t *testing.T) {
	sem := []SearchResult{
		{NodeID: "both", Rank: 1, Score: 0.9}, // appears in both
		{NodeID: "sem_only", Rank: 2, Score: 0.7},
		{NodeID: "low_sem", Rank: 3, Score: 0.3}, // appears in both, lower
	}
	lex := []SearchResult{
		{NodeID: "both", Rank: 1, Score: 0.8},    // top lexical too
		{NodeID: "low_sem", Rank: 2, Score: 0.5}, // also appears lexically
		{NodeID: "lex_only", Rank: 3, Score: 0.4},
	}
	out := RRFMerge(sem, lex, 60)
	if len(out) != 4 {
		t.Fatalf("expected 4 results (sem_only + low_sem + both + lex_only), got %d", len(out))
	}
	if out[0].NodeID != "both" {
		t.Errorf("item in both branches should top the fused ranking, got %s", out[0].NodeID)
	}
	if out[0].FinalRank != 1 {
		t.Errorf("FinalRank should be 1-based, got %d", out[0].FinalRank)
	}
	// Final score is rrf-only here (no per-branch weighting yet).
	expectedBoth := 1.0/float64(60+1) + 1.0/float64(60+1)
	if math.Abs(out[0].Score-expectedBoth) > 1e-9 {
		t.Errorf("expected Both score %v, got %v", expectedBoth, out[0].Score)
	}
}

// TestRRFMerge_PreservesLexRank is a regression check that we copy
// the lex rank into the fused result (the field is needed by the UI
// to highlight which branch surfaced which item).
func TestRRFMerge_PreservesLexRank(t *testing.T) {
	sem := []SearchResult{{NodeID: "x", Rank: 1, Score: 0.5}}
	lex := []SearchResult{{NodeID: "y", Rank: 1, Score: 0.9}} // not in sem
	out := RRFMerge(sem, lex, 60)
	var y SearchResult
	for _, r := range out {
		if r.NodeID == "y" {
			y = r
		}
	}
	if y.LexRank != 1 {
		t.Errorf("lex-only item should keep its LexRank=1, got %d", y.LexRank)
	}
	if y.Rank != 0 {
		t.Errorf("lex-only item should have semantic Rank=0, got %d", y.Rank)
	}
}

// TestSemanticSearch_NilEmbedderReturnsLexicalOnly ensures that the
// function gracefully degrades when Bifrost is unavailable: we don't
// return an error; we just emit the lexical branch.
func TestSemanticSearch_NilEmbedderReturnsLexicalOnly(t *testing.T) {
	lex := []SearchResult{
		{NodeID: "a", Rank: 1, Score: 0.9},
		{NodeID: "b", Rank: 2, Score: 0.5},
	}
	out, err := SemanticSearch(context.Background(), nil, "q", nil, lex, 5, 0.6, 0.4)
	if err != nil {
		t.Fatalf("nil embedder should not error, got %v", err)
	}
	if len(out) != 2 {
		t.Errorf("expected the 2 lexical rows back, got %d", len(out))
	}
}

// TestSemanticSearch_FusesAcrossBranches is the end-to-end story:
// semantic and lexical branches both contribute, the embedder is
// invoked once with the query, the result honors topN.
func TestSemanticSearch_FusesAcrossBranches(t *testing.T) {
	emb := &stubEmbedder{out: []float32{1, 0, 0}}
	rows := []SearchInput{
		{NodeID: "sem_top", Embedding: []float32{1, 0, 0}},
		{NodeID: "sem_lo", Embedding: []float32{0.5, 0, 0}},
	}
	lex := []SearchResult{
		{NodeID: "lex_top", Rank: 1, Score: 0.9},
		{NodeID: "sem_lo", Rank: 2, Score: 0.5}, // appears in both
	}
	out, err := SemanticSearch(context.Background(), emb, "the query", rows, lex, 5, 0.6, 0.4)
	if err != nil {
		t.Fatalf("SemanticSearch error: %v", err)
	}
	if emb.calls != 1 {
		t.Errorf("embedder should be called once, got %d", emb.calls)
	}
	if emb.queries[0] != "the query" {
		t.Errorf("embedder should see the query, got %q", emb.queries[0])
	}
	if len(out) > 5 {
		t.Errorf("topN not honored, got %d", len(out))
	}
	// sem_top (high sem cosine, no lex) and lex_top (no sem, high
	// lex) and sem_lo (appears in both) should all be in the result.
	names := map[string]bool{}
	for _, r := range out {
		names[r.NodeID] = true
	}
	for _, want := range []string{"sem_top", "lex_top", "sem_lo"} {
		if !names[want] {
			t.Errorf("expected %s in fused result, missing; got %+v", want, out)
		}
	}
}

// TestSemanticSearch_EmbedderErrorSurfaces verifies transient
// upstream failure (e.g. Bifrost 500) propagates to the caller so
// the tool returns the error to the agent.
func TestSemanticSearch_EmbedderErrorSurfaces(t *testing.T) {
	emb := &stubEmbedder{err: errors.New("upstream 502")}
	_, err := SemanticSearch(context.Background(), emb, "q", nil, nil, 5, 0.6, 0.4)
	if err == nil {
		t.Fatal("expected error from embedder, got nil")
	}
}
