package promptimprove

import (
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestResolveAcceptRunID_BestAndCycle(t *testing.T) {
	best := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	cycleRun := uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	job := db.GratiaEvalPromptImproveJob{
		BestRunID: uuid.NullUUID{UUID: best, Valid: true},
		Cycles:    []byte(`[{"index":2,"eval_run_id":"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb","proposed_prompt":"x"}]`),
	}
	if got := ResolveAcceptRunID(job, nil); got != best {
		t.Fatalf("best: got %s want %s", got, best)
	}
	idx := 2
	if got := ResolveAcceptRunID(job, &idx); got != cycleRun {
		t.Fatalf("cycle: got %s want %s", got, cycleRun)
	}
	missing := 9
	if got := ResolveAcceptRunID(job, &missing); got != best {
		t.Fatalf("missing cycle falls back to best: got %s", got)
	}
}

func TestSummarizeResponseTrace_WithAndWithoutEvidence(t *testing.T) {
	// Legacy response without evidence still works cleanly.
	legacy := []byte(`{"content":"ok","trace":{"tools_executed":[{"name":"search_knowledge","ok":true}]}}`)
	if got := summarizeResponseTrace(legacy); got != "tools: search_knowledge(ok)" {
		t.Fatalf("legacy trace=%q", got)
	}
	// Response with evidence includes tools + cited docs.
	withEv := []byte(`{"content":"ok","trace":{"tools_executed":[{"name":"lookup_definition","ok":false}]},"evidence":{"citations":[{"file_name":"politica.pdf"},{"file_name":"politica.pdf"},{"source_uri":"doc://2"}]}}`)
	if got := summarizeResponseTrace(withEv); got != "tools: lookup_definition(err) | docs: politica.pdf, doc://2" {
		t.Fatalf("evidence trace=%q", got)
	}
	// Empty/invalid JSON returns empty without error.
	if got := summarizeResponseTrace([]byte(`{"content":"bare"}`)); got != "" {
		t.Fatalf("bare trace=%q", got)
	}
}
