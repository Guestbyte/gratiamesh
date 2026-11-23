package retrieval

import (
	"strings"

	"github.com/cloudwego/eino/schema"
)

// PrecisionAtK returns the fraction of the top-K docs whose ID is in
// the expected set. It is the simplest possible retrieval-quality
// signal: hit @ K. The caller decides where the expected set comes
// from (a curated dataset, an evaluation run, a user "thumbs up").
//
// When expectedIDs is empty we return 0 (no ground truth available).
func PrecisionAtK(docs []*schema.Document, expectedIDs map[string]struct{}, k int) float64 {
	if len(docs) == 0 || len(expectedIDs) == 0 {
		return 0
	}
	if k <= 0 {
		k = len(docs)
	}
	if k > len(docs) {
		k = len(docs)
	}
	hits := 0
	for i := 0; i < k; i++ {
		if _, ok := expectedIDs[docs[i].ID]; ok {
			hits++
		}
	}
	return float64(hits) / float64(k)
}

// ContainsAnyGroundTruth is a lightweight check used by the RAG
// middleware: when an evaluation set is configured for an agent, we
// annotate the retrieved docs with their relevance label so the UI can
// surface a "retrieval quality" hint.
func ContainsAnyGroundTruth(docs []*schema.Document, expectedIDs map[string]struct{}) []*schema.Document {
	if len(expectedIDs) == 0 {
		return docs
	}
	for _, d := range docs {
		if d.MetaData == nil {
			d.MetaData = map[string]any{}
		}
		if _, ok := expectedIDs[d.ID]; ok {
			d.MetaData["ground_truth"] = true
		}
	}
	return docs
}

// NormalizeGroundTruthTokens builds an expected-IDs set from a
// whitespace-delimited ID list. Useful for evaluation fixtures.
func NormalizeGroundTruthTokens(raw string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, t := range strings.Fields(raw) {
		t = strings.TrimSpace(t)
		if t != "" {
			out[t] = struct{}{}
		}
	}
	return out
}
