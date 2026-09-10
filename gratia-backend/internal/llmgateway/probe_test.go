package llmgateway

import (
	"testing"

	"gratia/internal/db"
)

func TestFriendlyProbeError(t *testing.T) {
	msg := FriendlyProbeError(nil, false)
	if msg != "" {
		t.Fatalf("expected empty, got %q", msg)
	}
	got := FriendlyProbeError(errProbeSample("chat completions: status 401: unauthorized"), false)
	if got == "" || got == "unauthorized" {
		t.Fatalf("unexpected: %q", got)
	}
}

type errProbeSample string

func (e errProbeSample) Error() string { return string(e) }

func TestChatModelID(t *testing.T) {
	// When modelName carries a provider prefix that matches the LLM provider, it is stripped.
	id, err := chatModelID(dbLLMStub("openrouter", "openrouter/gpt-4o-mini"))
	if err != nil || id != "openrouter/gpt-4o-mini" {
		t.Fatalf("got %q err=%v", id, err)
	}
	// When modelName carries a different provider prefix, it is preserved.
	id2, err := chatModelID(dbLLMStub("openrouter", "openai/gpt-4o-mini"))
	if err != nil || id2 != "openrouter/openai/gpt-4o-mini" {
		t.Fatalf("got %q err=%v", id2, err)
	}
}

func dbLLMStub(provider, model string) db.GratiaLLM {
	return db.GratiaLLM{Provider: provider, ModelName: model, Name: "test"}
}
