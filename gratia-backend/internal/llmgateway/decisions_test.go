package llmgateway

import "testing"

func TestOpenRouterAPIRootAndDecisionsEndpoint(t *testing.T) {
	if got := openRouterAPIRoot(""); got != "https://openrouter.ai/api" {
		t.Fatalf("default root = %q", got)
	}
	if got := openRouterAPIRoot("https://openrouter.ai/api/v1"); got != "https://openrouter.ai/api" {
		t.Fatalf("strip /v1 = %q", got)
	}
	if got := DecisionsEndpoint("https://openrouter.ai/api/v1"); got != "https://openrouter.ai/api/alpha/decisions" {
		t.Fatalf("endpoint = %q", got)
	}
}
