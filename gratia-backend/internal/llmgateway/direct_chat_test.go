package llmgateway

import "testing"

func TestDirectUpstreamModelID(t *testing.T) {
	got := directUpstreamModelID("openrouter", "openrouter/google/gemini-2.5-flash-image")
	if got != "google/gemini-2.5-flash-image" {
		t.Fatalf("got %q", got)
	}
	got = directUpstreamModelID("google", "gemini/gemini-2.0-flash")
	if got != "gemini-2.0-flash" {
		t.Fatalf("got %q", got)
	}
}
