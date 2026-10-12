package llmgateway

import (
	"errors"
	"strings"
	"testing"
)

func TestParseChatCompletionFinishReasonError(t *testing.T) {
	raw := []byte(`{"choices":[{"finish_reason":"error","message":{"role":"assistant","content":""}}]}`)
	_, _, _, err := parseChatCompletionBytes(raw)
	if !errors.Is(err, ErrUpstreamEmptyCompletion) {
		t.Fatalf("got %v want ErrUpstreamEmptyCompletion", err)
	}
}

func TestParseChatCompletionRejectsOversizedUpstreamBody(t *testing.T) {
	_, _, _, err := parseChatCompletion(strings.NewReader(strings.Repeat("x", (16<<20)+1)))
	if err == nil || !strings.Contains(err.Error(), "exceeds the 16 MiB limit") {
		t.Fatalf("oversized completion error=%v, want bounded-body rejection", err)
	}
}

func TestParseChatCompletionOK(t *testing.T) {
	raw := []byte(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"hi"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	msg, p, c, err := parseChatCompletionBytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Content != "hi" || p != 1 || c != 1 {
		t.Fatalf("msg=%+v p=%d c=%d", msg, p, c)
	}
}
