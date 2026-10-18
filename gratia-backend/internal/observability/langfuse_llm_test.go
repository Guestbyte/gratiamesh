package observability

import "testing"

func TestPromptJSONFromChatRequestBody(t *testing.T) {
	body := []byte(`{"model":"gpt-4","messages":[{"role":"user","content":"hola"}]}`)
	got := PromptJSONFromChatRequestBody(body)
	if got == "" {
		t.Fatal("expected prompt json")
	}
	if got != `[{"content":"hola","role":"user"}]` && got != `[{"role":"user","content":"hola"}]` {
		t.Fatalf("unexpected: %s", got)
	}
}
