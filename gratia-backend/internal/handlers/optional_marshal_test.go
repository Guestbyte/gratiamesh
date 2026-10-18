package handlers

import (
	"encoding/json"
	"testing"
)

func TestOptionalFieldsMarshalRoundtrip(t *testing.T) {
	temp := 0.3
	effort := "high"
	req := CreateAgentRequest{
		Name: "Created Agent", AgentType: "leaf", LLMID: "00000000-0000-0000-0000-000000000001",
		Description: "Test", SystemPrompt: "You help", Temperature: &temp, ReasoningEffort: &effort,
		Enabled: true, ChatMemoryLimit: 20,
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var got CreateAgentRequest
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal: %v body=%s", err, body)
	}
	if got.Name != req.Name || got.AgentType != req.AgentType {
		t.Fatalf("got=%+v", got)
	}
}
