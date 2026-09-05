package promptimprove_test

import (
	"testing"

	"gratia/internal/db"
	"gratia/internal/eval/promptimprove"
)

func TestResolveAcceptPrompt(t *testing.T) {
	job := db.GratiaEvalPromptImproveJob{
		BestPrompt: "BEST",
		Cycles:     []byte(`[{"index":0,"proposed_prompt":"BASE"},{"index":2,"proposed_prompt":"C2"}]`),
	}
	got, err := promptimprove.ResolveAcceptPrompt(job, promptimprove.AcceptOptions{})
	if err != nil || got != "BEST" {
		t.Fatalf("best: %q %v", got, err)
	}
	got, err = promptimprove.ResolveAcceptPrompt(job, promptimprove.AcceptOptions{Prompt: "  OV  "})
	if err != nil || got != "OV" {
		t.Fatalf("override: %q %v", got, err)
	}
	idx := 2
	got, err = promptimprove.ResolveAcceptPrompt(job, promptimprove.AcceptOptions{CycleIndex: &idx})
	if err != nil || got != "C2" {
		t.Fatalf("cycle: %q %v", got, err)
	}
	bad := 99
	if _, err := promptimprove.ResolveAcceptPrompt(job, promptimprove.AcceptOptions{CycleIndex: &bad}); err == nil {
		t.Fatal("expected missing cycle")
	}
}
