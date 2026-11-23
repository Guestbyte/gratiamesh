package metrics

import (
	"strings"
	"testing"
)

func TestRAGMetricsCounters(t *testing.T) {
	resetRAGMetricsForTest()

	AddRetrievalRequest()
	AddRetrievalRequest()
	AddRetrievalError()
	AddRerankerRequest()
	AddRerankerError()
	AddRerankerDegraded()
	ObserveRetrievalDocs(50, 10)
	ObserveRetrievalDocs(50, 10)

	req, errs, rrReq, rrErr, rrDeg, runs, kept, pool := SnapshotRAG()
	if req != 2 || errs != 1 || rrReq != 1 || rrErr != 1 || rrDeg != 1 {
		t.Fatalf("counters wrong: %d/%d/%d/%d/%d", req, errs, rrReq, rrErr, rrDeg)
	}
	if runs != 2 || kept != 20 || pool != 100 {
		t.Fatalf("docs wrong: runs=%d kept=%d pool=%d", runs, kept, pool)
	}
}

func TestWriteRAGPrometheus_EmptySnapshot(t *testing.T) {
	resetRAGMetricsForTest()
	var buf strings.Builder
	WriteRAGPrometheus(&buf)

	out := buf.String()
	for _, want := range []string{
		"rag_retrieval_requests_total 0",
		"rag_retrieval_errors_total 0",
		"rag_reranker_requests_total 0",
		"rag_reranker_errors_total 0",
		"rag_reranker_degraded_total 0",
		"rag_retrieval_doc_runs_total 0",
		"rag_retrieved_docs_kept 0",
		"rag_candidate_pool_docs_total 0",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in output:\n%s", want, out)
		}
	}
	// No averages when no runs have been recorded.
	if strings.Contains(out, "rag_avg_") {
		t.Errorf("expected no averages when docRuns=0:\n%s", out)
	}
}

func TestWriteRAGPrometheus_AveragesWhenRunsExist(t *testing.T) {
	resetRAGMetricsForTest()
	ObserveRetrievalDocs(50, 10)
	ObserveRetrievalDocs(50, 10)

	var buf strings.Builder
	WriteRAGPrometheus(&buf)

	out := buf.String()
	if !strings.Contains(out, "rag_avg_kept_per_run 10.0000") {
		t.Errorf("missing avg_kept_per_run 10.0000:\n%s", out)
	}
	if !strings.Contains(out, "rag_avg_pool_per_run 50.0000") {
		t.Errorf("missing avg_pool_per_run 50.0000:\n%s", out)
	}
	if !strings.Contains(out, "rag_avg_pool_to_kept_ratio 5.0000") {
		t.Errorf("missing pool:kept ratio 5.0000:\n%s", out)
	}
}
