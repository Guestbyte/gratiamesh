package handlers

import "testing"

func TestSummarizeUpstreamError(t *testing.T) {
	body := []byte(`{"error":{"message":"model not found","type":"invalid_request_error"}}`)
	got := summarizeUpstreamError(body)
	if got != "model not found" {
		t.Fatalf("got %q", got)
	}
}

func TestParseChatRequestMeta(t *testing.T) {
	raw := []byte(`{"model":"my-llm","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	meta := parseChatRequestMeta(raw)
	if meta.Model != "my-llm" || !meta.Stream || meta.MessageCount != 1 {
		t.Fatalf("meta=%+v", meta)
	}
}
