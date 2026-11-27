package chatmedia

import "testing"

func TestResolveToolExecutionsLatencyMS(t *testing.T) {
	out := ResolveToolExecutions([]ToolExecutionInput{
		{Name: "search_knowledge", LatencyMS: 1200},
		{Name: "noop", LatencyMS: 0},
	})
	if len(out) != 2 {
		t.Fatalf("len=%d", len(out))
	}
	if out[0]["latency_ms"] != "1200" {
		t.Fatalf("want latency_ms=1200 got %q", out[0]["latency_ms"])
	}
	if _, ok := out[1]["latency_ms"]; ok {
		t.Fatalf("zero latency should omit field")
	}
}
