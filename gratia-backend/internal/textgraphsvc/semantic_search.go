// Package textgraphsvc — Fase 4 (docs/GRAPH_MEMORY_PLAN.md §T4.4).
//
// semantic_search.go implements the semantic half of search_graph_nodes.
// The lexical half (ILIKE + trigram, unchanged from Fase 1) lives in
// graphrepo. The two halves are fused at the caller via Reciprocal Rank
// Fusion (RRF, k=60) — same algorithm the EinoHybridRetriever uses for
// vector + lexical RAG.
//
// Why a separate file? Because cosine-top-k computation lives entirely
// in this package and the rest of the search pipeline is unchanged. It
// is also small enough to keep testable in isolation.
package textgraphsvc

import "context"

// Embedder is the dependency the semantic search needs. We declare a
// tiny interface here rather than importing llmgateway directly to keep
// this package decoupled (and to make tests possible without real Bifrost).
type Embedder interface {
	// Embed returns a vector of len == dim, or an error. The dim is
	// recorded alongside each row in
	// knowledge_graph_node_embeddings.dim so callers can detect
	// dim-mismatch without a separate table.
	Embed(ctx context.Context, text string) ([]float32, error)
}

// SearchInput is one row from knowledge_graph_node_embeddings.
type SearchInput struct {
	NodeID     string
	Name       string
	Label      string
	Properties string // optional, used to enrich display only
	Embedding  []float32
}

// SearchResult is the top-k from cosine against the query, post-RRF.
type SearchResult struct {
	NodeID    string
	Name      string
	Label     string
	Score     float64
	Rank      int // 1-based rank within the semantic branch (0 if absent)
	LexRank   int // 1-based rank within the lexical branch (0 if absent)
	FinalRank int // 1-based; populated after RRF
}

// CosineTopK computes cosine(query, v) for every input and returns the
// top-k sorted by descending score. Zero-magnitude inputs are skipped.
// Pure function; the caller is responsible for the embedding API call.
func CosineTopK(query []float32, inputs []SearchInput, k int) []SearchResult {
	if k <= 0 || len(inputs) == 0 || len(query) == 0 {
		return nil
	}
	qMag := 0.0
	for _, v := range query {
		qMag += float64(v) * float64(v)
	}
	if qMag == 0 {
		return nil
	}
	qMag = sqrt(qMag)
	out := make([]SearchResult, 0, len(inputs))
	for _, in := range inputs {
		if len(in.Embedding) == 0 || len(query) != len(in.Embedding) {
			continue
		}
		var dot, iMag float64
		for i, v := range in.Embedding {
			dot += float64(query[i]) * float64(v)
			iMag += float64(v) * float64(v)
		}
		if iMag == 0 {
			continue
		}
		out = append(out, SearchResult{
			NodeID: in.NodeID,
			Name:   in.Name,
			Label:  in.Label,
			Score:  dot / (qMag * sqrt(iMag)),
		})
	}
	sortResultsByScoreDesc(out)
	if len(out) > k {
		out = out[:k]
	}
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}

// RRFMerge fuses semantic-ranked and lexical-ranked slices using
// Reciprocal Rank Fusion (k=60). Items in both branches add up;
// items in only one receive that branch's contribution only.
//
// k=60 is the standard RRF dampening constant; we parameterize it
// so the search tool can tune later if observed quality suggests
// different values per language.
func RRFMerge(sem, lex []SearchResult, rrfK int) []SearchResult {
	if rrfK <= 0 {
		rrfK = 60
	}
	scores := map[string]float64{}
	info := map[string]SearchResult{}
	for _, r := range sem {
		key := r.NodeID
		scores[key] += 1.0 / float64(rrfK+r.Rank)
		info[key] = r
	}
	for _, r := range lex {
		key := r.NodeID
		scores[key] += 1.0 / float64(rrfK+r.Rank)
		if existing, ok := info[key]; ok {
			existing.LexRank = r.Rank
			info[key] = existing
		} else {
			r.LexRank = r.Rank
			info[key] = r
		}
	}
	out := make([]SearchResult, 0, len(info))
	for _, r := range info {
		key := r.NodeID
		out = append(out, SearchResult{
			NodeID:  r.NodeID,
			Name:    r.Name,
			Label:   r.Label,
			LexRank: r.LexRank,
			Score:   scores[key],
		})
	}
	sortResultsByScoreDesc(out)
	for i := range out {
		out[i].FinalRank = i + 1
	}
	return out
}

// SemanticSearch runs the full pipeline used by the search_graph_nodes
// tool: embed query, cosine top-k against the knowledge's embedded
// nodes, fuse with the lexical results already produced by
// graphrepo.SearchNodes, return top-n with weighted RRF.
//
// Lexical results are passed in (rather than re-computed here) so the
// tool's caller keeps control over how lexical results are bounded.
// Weights default to 0.6 semantic / 0.4 lexical because the
// embedding-based retrieval has been empirically stronger in the
// hybrid RAG stack.
func SemanticSearch(
	ctx context.Context,
	embedder Embedder,
	query string,
	rows []SearchInput,
	lexResults []SearchResult,
	topN int,
	weightSem, weightLex float64,
) ([]SearchResult, error) {
	if embedder == nil {
		return lexResults, nil
	}
	qVec, err := embedder.Embed(ctx, query)
	if err != nil {
		return nil, err
	}
	sem := CosineTopK(qVec, rows, topN*2)
	lex := trimLexToTopN(lexResults, topN*2)
	combined := RRFMerge(sem, lex, 60)
	for i := range combined {
		semC := 0.0
		if combined[i].Rank > 0 {
			semC = 1.0 / float64(60+combined[i].Rank)
		}
		lexC := 0.0
		if combined[i].LexRank > 0 {
			lexC = 1.0 / float64(60+combined[i].LexRank)
		}
		combined[i].Score = weightSem*semC + weightLex*lexC
	}
	sortResultsByScoreDesc(combined)
	if len(combined) > topN {
		combined = combined[:topN]
	}
	for i := range combined {
		combined[i].FinalRank = i + 1
	}
	return combined, nil
}

func trimLexToTopN(lex []SearchResult, n int) []SearchResult {
	if len(lex) <= n {
		return lex
	}
	return lex[:n]
}

// sortResultsByScoreDesc is a tiny insertion sort so we don't pull in
// the sort package for a 5-line sort. n is small (typically <= 50 for
// top-k search) so insertion sort is fine.
func sortResultsByScoreDesc(s []SearchResult) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j].Score > s[j-1].Score; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// sqrt is a tiny math helper kept local to avoid the import noise of
// math.Sqrt in a file that only does cosine math. 8 iterations of
// Newton's method is more than enough for float64 cosine precision.
func sqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	z := x
	for i := 0; i < 8; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}
