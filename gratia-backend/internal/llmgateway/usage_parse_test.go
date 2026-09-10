package llmgateway

import "testing"

func TestParseUsageFromChatBody_JSON(t *testing.T) {
	body := []byte(`{"choices":[{"message":{"content":"hi"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
	in, out := ParseUsageFromChatBody(body)
	if in != 10 || out != 5 {
		t.Fatalf("got in=%d out=%d, want 10/5", in, out)
	}
}

func TestParseUsageFromChatBody_SSE(t *testing.T) {
	body := []byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"lo\"}}],\"usage\":null}\n\n" +
		"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":42,\"completion_tokens\":7}}\n\n" +
		"data: [DONE]\n\n")
	in, out := ParseUsageFromChatBody(body)
	if in != 42 || out != 7 {
		t.Fatalf("got in=%d out=%d, want 42/7", in, out)
	}
}

func TestParseUsageFromChatBody_empty(t *testing.T) {
	in, out := ParseUsageFromChatBody(nil)
	if in != 0 || out != 0 {
		t.Fatalf("got in=%d out=%d", in, out)
	}
}
