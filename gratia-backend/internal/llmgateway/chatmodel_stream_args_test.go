package llmgateway

import (
	"fmt"
	"testing"
)

func TestExtractArgsPayload_joinsStreamFragments(t *testing.T) {
	chunks := []string{"{", `"limit":`, "10", "}"}
	var acc string
	for _, frag := range chunks {
		env := fmt.Sprintf(`{"_idx":0,"args":%s}`, jsonString(frag))
		acc += extractArgsPayload(env)
	}
	if acc != `{"limit":10}` {
		t.Fatalf("got %q", acc)
	}
}

func TestExtractArgsPayload_emptyObjectIsObject(t *testing.T) {
	env := fmt.Sprintf(`{"_idx":0,"args":%s}`, jsonString("{}"))
	if got := extractArgsPayload(env); got != "{}" {
		t.Fatalf("got %q", got)
	}
}
