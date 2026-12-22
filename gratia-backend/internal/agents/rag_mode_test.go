package agents

import "testing"

func TestNormalizeRagMode(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", RagModeAlways},
		{"always", RagModeAlways},
		{"ALWAYS", RagModeAlways},
		{"tool_only", RagModeToolOnly},
		{"auto", RagModeAuto},
		{"garbage", RagModeAlways},
	}
	for _, c := range cases {
		if got := NormalizeRagMode(c.in); got != c.want {
			t.Errorf("NormalizeRagMode(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

func TestShouldPreInjectRAG_ToolOnlyAlwaysFalse(t *testing.T) {
	if ShouldPreInjectRAG(RagModeToolOnly, "dame la lista completa de tours") {
		t.Fatal("tool_only must never pre-inject")
	}
	if ShouldPreInjectRAG(RagModeToolOnly, "qué tiempo hace") {
		t.Fatal("tool_only must never pre-inject even on factual queries")
	}
}

func TestShouldPreInjectRAG_AlwaysAlwaysTrue(t *testing.T) {
	if !ShouldPreInjectRAG(RagModeAlways, "") {
		t.Fatal("always must pre-inject even when query is empty (preserves prior behavior)")
	}
	if !ShouldPreInjectRAG(RagModeAlways, "qué tiempo hace") {
		t.Fatal("always must pre-inject for any non-empty query")
	}
}

func TestShouldPreInjectRAG_AutoHeuristic(t *testing.T) {
	if !ShouldPreInjectRAG(RagModeAuto, "qué tiempo hace en Madrid") {
		t.Fatal("factual lookup should pre-inject")
	}
	deferring := []string{
		"compare las playas del norte y sur",
		"enumera todos los tours disponibles",
		"relación entre clima y turismo",
		"diferencia entre costa y sierra",
		"playa vs. montaña",
	}
	for _, q := range deferring {
		if ShouldPreInjectRAG(RagModeAuto, q) {
			t.Errorf("auto should defer for %q", q)
		}
	}
}
