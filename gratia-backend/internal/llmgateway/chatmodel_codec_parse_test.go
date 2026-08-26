package llmgateway

import (
	"errors"
	"testing"
)

func TestParseChatCompletionFinishReasonError(t *testing.T) {
	raw := []byte(`{"choices":[{"finish_reason":"error","message":{"role":"assistant","content":""}}]}`)
	_, _, _, err := parseChatCompletionBytes(raw)
	if !errors.Is(err, ErrUpstreamEmptyCompletion) {
		t.Fatalf("got %v want ErrUpstreamEmptyCompletion", err)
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
