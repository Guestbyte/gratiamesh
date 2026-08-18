package responses_test

import (
	"encoding/json"
	"testing"

	"gratia/internal/responses"

	"github.com/cloudwego/eino/schema"
)

func TestEstimateInputTokens_String(t *testing.T) {
	body := responses.RequestBody{
		Input: json.RawMessage(`"hello world"`),
	}
	got := responses.EstimateInputTokens(body, nil)
	if got <= 0 {
		t.Fatalf("expected positive estimate, got %d", got)
	}
}

func TestEstimateInputTokens_WithInstructions(t *testing.T) {
	withInstr := responses.EstimateInputTokens(responses.RequestBody{
		Input:        json.RawMessage(`"hi"`),
		Instructions: "be verbose and include detailed context",
	}, nil)
	without := responses.EstimateInputTokens(responses.RequestBody{
		Input: json.RawMessage(`"hi"`),
	}, nil)
	if withInstr <= without {
		t.Fatalf("instructions should increase estimate: with=%d without=%d", withInstr, without)
	}
}

func TestEstimateInputTokens_ArrayInput(t *testing.T) {
	body := responses.RequestBody{
		Input: json.RawMessage(`[{"type":"input_text","text":"hello array"}]`),
	}
	got := responses.EstimateInputTokens(body, nil)
	if got <= 0 {
		t.Fatalf("expected positive estimate, got %d", got)
	}
}

func TestBuildMessagesFromResponseInput_String(t *testing.T) {
	msgs, err := responses.BuildMessagesFromResponseInput(json.RawMessage(`"ping"`), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Role != schema.User || msgs[0].Content != "ping" {
		t.Fatalf("unexpected msgs: %+v", msgs)
	}
}

func TestBuildMessagesFromResponseInput_FunctionCallOutput(t *testing.T) {
	input := json.RawMessage(`[{"type":"function_call_output","call_id":"call_1","output":"ok"}]`)
	msgs, err := responses.BuildMessagesFromResponseInput(input, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Role != schema.Tool || msgs[0].ToolCallID != "call_1" {
		t.Fatalf("unexpected msgs: %+v", msgs)
	}
}

func TestNormalizeRequestBody_StoreFalseOmitted(t *testing.T) {
	raw := []byte(`{"model":"m","input":"x","store":false}`)
	out, body, err := responses.NormalizeRequestBody(raw)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	if _, ok := m["store"]; ok {
		t.Fatal("store should be omitted when false")
	}
	if body.Model != "m" {
		t.Fatalf("model=%q", body.Model)
	}
}

func TestParseRequestBody_RejectsTools(t *testing.T) {
	_, err := responses.ParseRequestBody([]byte(`{"model":"a","input":"x","tools":[{"type":"function"}]}`))
	if err == nil {
		t.Fatal("expected error for tools in body")
	}
}

func TestNormalizeRequestBody_StoreTrue(t *testing.T) {
	raw := []byte(`{"model":"m","input":"x","store":true}`)
	out, _, err := responses.NormalizeRequestBody(raw)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	if store, ok := m["store"].(bool); !ok || !store {
		t.Fatalf("store should remain true: %+v", m)
	}
}

func TestBuildMessagesFromResponseInput_WithHistory(t *testing.T) {
	history := []*schema.Message{{Role: schema.User, Content: "earlier"}}
	msgs, err := responses.BuildMessagesFromResponseInput(json.RawMessage(`"follow up"`), "", history)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[1].Content != "follow up" {
		t.Fatalf("msgs=%+v", msgs)
	}
}

func TestBuildMessagesFromResponseInput_Instructions(t *testing.T) {
	msgs, err := responses.BuildMessagesFromResponseInput(json.RawMessage(`"hi"`), "be brief", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Role != schema.System {
		t.Fatalf("msgs=%+v", msgs)
	}
}

func TestInputPreview_String(t *testing.T) {
	got := responses.InputPreview(json.RawMessage(`"hello preview"`))
	if got != "hello preview" {
		t.Fatalf("got=%q", got)
	}
}

func TestMessagesFromJSON_RoundTrip(t *testing.T) {
	orig := []*schema.Message{
		{Role: schema.User, Content: "a"},
		{Role: schema.Assistant, Content: "b"},
	}
	raw, err := responses.MessagesToJSON(orig)
	if err != nil {
		t.Fatal(err)
	}
	got, err := responses.MessagesFromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Content != "b" {
		t.Fatalf("got=%+v", got)
	}
}

func TestIsGratiaResponseID(t *testing.T) {
	if !responses.IsGratiaResponseID("resp_abc") {
		t.Fatal("expected resp_ prefix")
	}
	if responses.IsGratiaResponseID("chatcmpl-1") {
		t.Fatal("unexpected")
	}
}

func TestIsGratiaConversationID(t *testing.T) {
	if !responses.IsGratiaConversationID("conv_abc") {
		t.Fatal("expected conv prefix")
	}
}
