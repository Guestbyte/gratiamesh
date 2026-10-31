package llmgateway

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestExtractArgsPayload_joinsStreamFragments(t *testing.T) {
	chunks := []string{"{", `"limit":`, "10", "}"}
	var acc string
	for _, frag := range chunks {
		env := fmt.Sprintf(`{"_idx":0,"args":%s}`, jsonString(frag))
		acc += extractArgsPayload(env)
	}
	if acc != `{"limit":10}` {
		t.Fatalf("got %q", acc)
	}
}

func TestOpenAIToolCallDeltasAssemble(t *testing.T) {
	parts := []struct {
		id, name, args string
	}{
		{id: "call_1", name: "search", args: ""},
		{args: `{"q":`},
		{args: `"hi"}`},
	}
	var acc, id, name string
	for _, p := range parts {
		raw, err := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{
				"tool_calls": []any{map[string]any{
					"index": 0,
					"id":    p.id,
					"function": map[string]any{
						"name":      p.name,
						"arguments": p.args,
					},
				}},
			}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		msg, ok := decodeStreamChunk(string(raw))
		if !ok || len(msg.ToolCalls) != 1 {
			t.Fatalf("chunk not decoded: %s", raw)
		}
		tc := msg.ToolCalls[0]
		if tc.ID != "" {
			id = tc.ID
		}
		if tc.Function.Name != "" {
			name = tc.Function.Name
		}
		acc += extractArgsPayload(tc.Function.Arguments)
	}
	if id != "call_1" || name != "search" || acc != `{"q":"hi"}` {
		t.Fatalf("id=%q name=%q args=%q", id, name, acc)
	}
}

func TestExtractArgsPayload_emptyObjectIsObject(t *testing.T) {
	env := fmt.Sprintf(`{"_idx":0,"args":%s}`, jsonString("{}"))
	if got := extractArgsPayload(env); got != "{}" {
		t.Fatalf("got %q", got)
	}
}
