package responses_test

import (
	"encoding/json"
	"strings"
	"testing"

	"gratia/internal/agentrun"
	"gratia/internal/llmgateway"
	"gratia/internal/responses"

	"github.com/cloudwego/eino/schema"
)

func TestMarshalAgentResponse_TextOnly(t *testing.T) {
	body, err := responses.MarshalAgentResponse("resp_abc", "agent:demo", agentrun.Result{
		Message: &schema.Message{Role: schema.Assistant, Content: "hello"},
	}, &llmgateway.UsageAccumulator{PromptTokens: 10, CompletionTokens: 5})
	if err != nil {
		t.Fatal(err)
	}
	var resp responses.ResponseObject
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID != "resp_abc" || resp.Status != "completed" {
		t.Fatalf("resp=%+v", resp)
	}
	if resp.Usage.TotalTokens != 15 {
		t.Fatalf("usage=%+v", resp.Usage)
	}
	if len(resp.Output) != 1 || resp.Output[0]["type"] != "message" {
		t.Fatalf("output=%+v", resp.Output)
	}
}

func TestMarshalAgentResponse_WithFunctionCalls(t *testing.T) {
	body, err := responses.MarshalAgentResponse("resp_tc", "agent:demo", agentrun.Result{
		ToolCalls: []schema.ToolCall{{
			ID: "call_1", Function: schema.FunctionCall{Name: "search", Arguments: `{"q":"x"}`},
		}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Output []map[string]any `json:"output"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Output) != 1 || resp.Output[0]["type"] != "function_call" {
		t.Fatalf("output=%+v", resp.Output)
	}
}

func TestOutputPreview_FromResponseJSON(t *testing.T) {
	raw := []byte(`{"output":[{"type":"message","content":[{"type":"output_text","text":"preview me"}]}]}`)
	if got := responses.OutputPreview(raw); got != "preview me" {
		t.Fatalf("got=%q", got)
	}
}

func TestParseUsageFromResponseBody(t *testing.T) {
	raw := []byte(`{"usage":{"input_tokens":3,"output_tokens":7,"total_tokens":10}}`)
	in, out := responses.ParseUsageFromResponseBody(raw)
	if in != 3 || out != 7 {
		t.Fatalf("in=%d out=%d", in, out)
	}
}

func TestParseUsageFromStreamEvent(t *testing.T) {
	raw := []byte(`{"type":"response.completed","response":{"usage":{"input_tokens":2,"output_tokens":4,"total_tokens":6}}}`)
	in, out := responses.ParseUsageFromStreamEvent(raw)
	if in != 2 || out != 4 {
		t.Fatalf("in=%d out=%d", in, out)
	}
}

func TestBuildCompletedFromAccumulator(t *testing.T) {
	obj := responses.BuildCompletedFromAccumulator("resp_x", "m", "text", nil, &llmgateway.UsageAccumulator{
		PromptTokens: 1, CompletionTokens: 2,
	})
	if obj.ID != "resp_x" || obj.Status != "completed" {
		t.Fatalf("obj=%+v", obj)
	}
	if len(obj.Output) != 1 {
		t.Fatalf("output=%+v", obj.Output)
	}
}

func TestNewPublicResponseID_Prefix(t *testing.T) {
	id := responses.NewPublicResponseID()
	if !strings.HasPrefix(id, "resp_") {
		t.Fatalf("id=%q", id)
	}
}

func TestNewPublicConversationID_Prefix(t *testing.T) {
	id := responses.NewPublicConversationID()
	if !strings.HasPrefix(id, "conv_") {
		t.Fatalf("id=%q", id)
	}
}
