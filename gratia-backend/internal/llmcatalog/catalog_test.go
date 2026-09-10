package llmcatalog

import "testing"

func TestLookupOverlay(t *testing.T) {
	entry, ok := LookupOverlay("openrouter", "deepseek/deepseek-v4-flash")
	if !ok {
		t.Fatal("expected overlay entry")
	}
	if entry.Recommendation != "validated" {
		t.Fatalf("recommendation=%q", entry.Recommendation)
	}
	if len(entry.Categories) == 0 {
		t.Fatal("expected categories")
	}
}

func TestInferCapabilities(t *testing.T) {
	caps := InferCapabilities(
		[]string{"tools", "reasoning_effort"},
		[]string{"text", "image"},
		"text+image->text",
	)
	if !caps.Tools || !caps.Vision || !caps.Reasoning {
		t.Fatalf("caps=%+v", caps)
	}
}

func TestMatchCapabilityFilter(t *testing.T) {
	caps := Capabilities{Tools: true}
	if !MatchCapabilityFilter(caps, "tools") {
		t.Fatal("expected tools match")
	}
	if MatchCapabilityFilter(caps, "vision") {
		t.Fatal("expected no vision match")
	}
}

func TestNormalizeModelNameStripPrefix(t *testing.T) {
	got := NormalizeModelName("openrouter", "openrouter/deepseek/deepseek-v4-flash", "")
	if got != "deepseek/deepseek-v4-flash" {
		t.Fatalf("got=%q", got)
	}
}

func TestRecommendationsNonEmpty(t *testing.T) {
	rows := Recommendations()
	if len(rows) == 0 {
		t.Fatal("expected use case matrix")
	}
}
