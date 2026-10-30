package handlers

import (
	"testing"

	"gratia/internal/llmgateway"
)

func TestBuildCreateLLMParams_ReasoningEffort(t *testing.T) {
	high := "high"
	params, err := buildCreateLLMParams(LLMRequest{
		Name: "m", Provider: "openrouter", ModelName: "x", Enabled: true, ReasoningEffort: &high,
	}, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if !params.ReasoningEffort.Valid || params.ReasoningEffort.String != "high" {
		t.Fatalf("got %+v", params.ReasoningEffort)
	}

	bad := "turbo"
	_, err = buildCreateLLMParams(LLMRequest{
		Name: "m", Provider: "openrouter", ModelName: "x", ReasoningEffort: &bad,
	}, []byte(`{}`))
	if err != errInvalidReasoningEffort {
		t.Fatalf("want invalid, got %v", err)
	}
}

func TestBuildCreateAgentParams_ReasoningEffort(t *testing.T) {
	none := "none"
	params, err := buildCreateAgentParams("ind", CreateAgentRequest{
		Name: "a", AgentType: "leaf", Enabled: true, ReasoningEffort: &none,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !params.ReasoningEffort.Valid || params.ReasoningEffort.String != "none" {
		t.Fatalf("got %+v", params.ReasoningEffort)
	}
	_ = llmgateway.ReasoningEffortNone
}

func TestBuildCreateAgentParams_ShowExecutionSteps(t *testing.T) {
	params, err := buildCreateAgentParams("ind", CreateAgentRequest{
		Name: "a", AgentType: "leaf", Enabled: true,
		ShowExecutionSteps: OptionalBool{Set: true, Value: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !params.ShowExecutionSteps.Valid || params.ShowExecutionSteps.Bool {
		t.Fatalf("got %+v", params.ShowExecutionSteps)
	}
}
