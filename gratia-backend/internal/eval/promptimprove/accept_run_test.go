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
