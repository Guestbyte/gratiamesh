package metrics

import (
	"fmt"
	"io"
	"sync/atomic"
)

// ragMetrics holds atomic counters for the RAG retrieval pipeline. They
// power the Prometheus /metrics output and the E5 RAG evaluation
// dashboard. All access is via the package-level helpers below so
// callers don't touch the atomics directly.
type ragMetrics struct {
	retrievalRequests    atomic.Uint64
	retrievalErrors      atomic.Uint64
	rerankerRequests     atomic.Uint64
	rerankerErrors       atomic.Uint64
	rerankerDegraded     atomic.Uint64 // count of times the fallback path ran
	retrievedDocsTotal   atomic.Uint64
	retrievedDocsKept    atomic.Uint64 // sum of len(docs) returned to the LLM
	candidatePoolTotal   atomic.Uint64 // sum of pre-rerank candidate counts
}

var rag = ragMetrics{}

// AddRetrievalRequest increments the request counter. Call once per
// Retrieve() invocation, regardless of outcome.
func AddRetrievalRequest() {
	rag.retrievalRequests.Add(1)
}

// AddRetrievalError counts a retrieval error. The hybrid search
// pipeline may log and continue; the counter is independent of the
// request counter so we can compute an error rate.
func AddRetrievalError() {
	rag.retrievalErrors.Add(1)
}

// AddRerankerRequest counts Reranker.Rerank() calls.
func AddRerankerRequest() {
	rag.rerankerRequests.Add(1)
}

// AddRerankerError counts Reranker.Rerank() errors.
func AddRerankerError() {
	rag.rerankerErrors.Add(1)
}

// AddRerankerDegraded counts cases where the retrieval pipeline fell
// back to topK by RRF score because the reranker failed.
func AddRerankerDegraded() {
	rag.rerankerDegraded.Add(1)
}

// ObserveRetrievalDocs records candidate pool size and final kept size.
// candidateCount is the pre-rerank pool; keptCount is the post-rerank
// (or topK fallback) result.
func ObserveRetrievalDocs(candidateCount, keptCount int) {
	if candidateCount > 0 {
		rag.candidatePoolTotal.Add(uint64(candidateCount))
	}
	if keptCount > 0 {
		rag.retrievedDocsKept.Add(uint64(keptCount))
	}
	rag.retrievedDocsTotal.Add(1)
}

// SnapshotRAG returns the current counter values. Used by tests and
// by WriteRAGPrometheus.
func SnapshotRAG() (requests, errors, rerankReq, rerankErr, rerankDeg, docRuns, docsKept, poolTotal uint64) {
	return rag.retrievalRequests.Load(),
		rag.retrievalErrors.Load(),
		rag.rerankerRequests.Load(),
		rag.rerankerErrors.Load(),
		rag.rerankerDegraded.Load(),
		rag.retrievedDocsTotal.Load(),
		rag.retrievedDocsKept.Load(),
		rag.candidatePoolTotal.Load()
}

// WriteRAGPrometheus emits RAG counters and ratios in Prometheus text
// format. Safe to call when no requests have been observed (all
// counters read as zero).
//
// Metrics:
//
//	rag_retrieval_requests_total         — total Retrieve() calls
//	rag_retrieval_errors_total           — Retrieve() errors
//	rag_reranker_requests_total          — Rerank() calls
//	rag_reranker_errors_total            — Rerank() errors
//	rag_reranker_degraded_total          — fallback hits
//	rag_retrieval_doc_runs_total         — Retrieve() calls that returned
//	                                        a non-empty doc set
//	rag_retrieved_docs_kept              — sum of post-rerank kept docs
//	rag_candidate_pool_docs_total        — sum of pre-rerank candidates
//	rag_avg_kept_per_run                 — derived from kept / runs
//	rag_avg_pool_per_run                 — derived from pool / runs
//	rag_avg_pool_to_kept_ratio           — pool / kept
func WriteRAGPrometheus(w io.Writer) {
	requests, errors, rerankReq, rerankErr, rerankDeg, docRuns, docsKept, poolTotal := SnapshotRAG()

	fmt.Fprintf(w, "# HELP rag_retrieval_requests_total Total RAG retrieval requests\n")
	fmt.Fprintf(w, "# TYPE rag_retrieval_requests_total counter\n")
	fmt.Fprintf(w, "rag_retrieval_requests_total %d\n", requests)

	fmt.Fprintf(w, "# HELP rag_retrieval_errors_total RAG retrieval errors (Retrieve failed)\n")
	fmt.Fprintf(w, "# TYPE rag_retrieval_errors_total counter\n")
	fmt.Fprintf(w, "rag_retrieval_errors_total %d\n", errors)

	fmt.Fprintf(w, "# HELP rag_reranker_requests_total Reranker invocations\n")
	fmt.Fprintf(w, "# TYPE rag_reranker_requests_total counter\n")
	fmt.Fprintf(w, "rag_reranker_requests_total %d\n", rerankReq)

	fmt.Fprintf(w, "# HELP rag_reranker_errors_total Reranker errors\n")
	fmt.Fprintf(w, "# TYPE rag_reranker_errors_total counter\n")
	fmt.Fprintf(w, "rag_reranker_errors_total %d\n", rerankErr)

	fmt.Fprintf(w, "# HELP rag_reranker_degraded_total Times the pipeline fell back to topK by RRF score\n")
	fmt.Fprintf(w, "# TYPE rag_reranker_degraded_total counter\n")
	fmt.Fprintf(w, "rag_reranker_degraded_total %d\n", rerankDeg)

	fmt.Fprintf(w, "# HELP rag_retrieval_doc_runs_total Retrieve calls that returned a non-empty doc set\n")
	fmt.Fprintf(w, "# TYPE rag_retrieval_doc_runs_total counter\n")
	fmt.Fprintf(w, "rag_retrieval_doc_runs_total %d\n", docRuns)

	fmt.Fprintf(w, "# HELP rag_retrieved_docs_kept Total docs kept after rerank (or topK fallback)\n")
	fmt.Fprintf(w, "# TYPE rag_retrieved_docs_kept counter\n")
	fmt.Fprintf(w, "rag_retrieved_docs_kept %d\n", docsKept)

	fmt.Fprintf(w, "# HELP rag_candidate_pool_docs_total Total pre-rerank candidates across all runs\n")
	fmt.Fprintf(w, "# TYPE rag_candidate_pool_docs_total counter\n")
	fmt.Fprintf(w, "rag_candidate_pool_docs_total %d\n", poolTotal)

	if docRuns > 0 {
		fmt.Fprintf(w, "rag_avg_kept_per_run %.4f\n", float64(docsKept)/float64(docRuns))
		fmt.Fprintf(w, "rag_avg_pool_per_run %.4f\n", float64(poolTotal)/float64(docRuns))
		if docsKept > 0 {
			fmt.Fprintf(w, "rag_avg_pool_to_kept_ratio %.4f\n", float64(poolTotal)/float64(docsKept))
		}
	}
}

// resetRAGMetricsForTest is test-only.
func resetRAGMetricsForTest() {
	rag = ragMetrics{}
}