package contextpolicy

import "testing"

func TestTokenizeExpandsSpanishAliases(t *testing.T) {
	toks := tokenize("muestra jobs fallidos")
	have := map[string]bool{}
	for _, t := range toks {
		have[t] = true
	}
	for _, need := range []string{"jobs", "fallidos", "failed"} {
		if !have[need] {
			t.Fatalf("missing token %q in %v", need, toks)
		}
	}
}

func TestFilterToolsSpanishFailedJobsHitsListJobs(t *testing.T) {
	metas := []ToolMeta{
		{Name: "gm_delete_agent", Description: "Delete an agent"},
		{Name: "gm_list_jobs", Description: "List background jobs by status failed pending"},
		{Name: "gm_health", Description: "health check"},
	}
	pol := &Policy{
		ToolRetrieval: ToolRetrievalSemantic,
		ToolCore:      []string{"gm_health"},
		ToolTopK:      3,
	}
	idxs := FilterTools(metas, "muestra jobs fallidos de background", pol, nil)
	names := map[string]bool{}
	for _, i := range idxs {
		names[metas[i].Name] = true
	}
	if !names["gm_list_jobs"] {
		t.Fatalf("expected gm_list_jobs, got %v", names)
	}
}
