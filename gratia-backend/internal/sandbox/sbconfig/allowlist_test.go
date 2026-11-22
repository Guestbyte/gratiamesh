package sbconfig

import "testing"

func TestParseAllowlistEmpty(t *testing.T) {
	a := ParseAllowlist([]byte(`{}`))
	if !a.Empty() {
		t.Fatalf("expected empty")
	}
}

func TestParseAllowlistAndMerge(t *testing.T) {
	a := ParseAllowlist([]byte(`{"runtime":{"agents":[" Invoice ","invoice"],"tools":["score"],"llms":["qwen"]}}`))
	if len(a.Agents) != 1 || a.Agents[0] != "Invoice" {
		t.Fatalf("agents=%v", a.Agents)
	}
	if !a.AllowsAgent("invoice") || !a.AllowsTool("score") || !a.AllowsLLM("qwen") {
		t.Fatalf("allow checks failed: %+v", a)
	}
	out, err := MergeIntoConfig([]byte(`{"egress":"internal"}`), a)
	if err != nil {
		t.Fatal(err)
	}
	b := ParseAllowlist(out)
	if b.Empty() || !b.AllowsTool("score") {
		t.Fatalf("merged=%s parsed=%+v", out, b)
	}
}
