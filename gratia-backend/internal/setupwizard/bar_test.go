package setupwizard

import "testing"

func TestEvaluateAcceptsVisionChatModel(t *testing.T) {
	reasons, probe := Evaluate(Snapshot{
		Vision:        true,
		ContextLength: 16384,
		Tools:         true,
		ParamsPresent: true,
	})
	if len(reasons) != 0 || probe {
		t.Fatalf("reasons=%v probe=%v", reasons, probe)
	}
}

func TestEvaluateRejectsEmbeddingsVisionContextAndTools(t *testing.T) {
	reasons, probe := Evaluate(Snapshot{
		Embeddings:    true,
		Vision:        false,
		ContextLength: 4096,
		Tools:         false,
		ParamsPresent: true,
	})
	if probe {
		t.Fatal("embedding models do not get a tool probe")
	}
	joined := stringsJoin(reasons)
	for _, want := range []string{"embedding", "image input", "16384", "tool calling"} {
		if !stringsContains(joined, want) {
			t.Fatalf("missing %q in %v", want, reasons)
		}
	}
}

func TestEvaluateRequestsToolProbeWhenParamsMissing(t *testing.T) {
	reasons, probe := Evaluate(Snapshot{
		Vision:        true,
		ContextLength: 32000,
		ParamsPresent: false,
	})
	if len(reasons) != 0 || !probe {
		t.Fatalf("reasons=%v probe=%v", reasons, probe)
	}
}

func TestAzureLiveProbeSnapshot(t *testing.T) {
	reasons, probe := Evaluate(AzureLiveProbeSnapshot())
	if len(reasons) != 0 || !probe {
		t.Fatalf("reasons=%v probe=%v", reasons, probe)
	}
}

func TestVisionFromModality(t *testing.T) {
	if !VisionFromModality("text+image->text", nil) {
		t.Fatal("modality should count as image input")
	}
	if VisionFromModality("text->text", nil) {
		t.Fatal("text-only modality is not vision")
	}
	if !VisionFromModality("", []string{"text", "image"}) {
		t.Fatal("input_modalities image should count")
	}
	if VisionFromModality("embedding", nil) {
		t.Fatal("embedding modality is not vision")
	}
}

func stringsJoin(parts []string) string {
	out := ""
	for _, p := range parts {
		out += p + "\n"
	}
	return out
}

func stringsContains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
