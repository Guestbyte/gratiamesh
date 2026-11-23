package chatprotocol

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestRequestToolsInclude(t *testing.T) {
	tools := []map[string]interface{}{
		{"function": map[string]interface{}{"name": "read_file"}},
		{"function": map[string]interface{}{"name": "attempt_completion"}},
	}
	if !RequestToolsInclude(tools, "attempt_completion") {
		t.Fatal("expected attempt_completion")
	}
	if RequestToolsInclude(tools, "write_to_file") {
		t.Fatal("expected false for undeclared tool")
	}
}

func TestExtractLeakedClientToolCalls(t *testing.T) {
	content := `Checking the directory.]<]model[>[<tool_call>
{"name": "list_files", "arguments": {"path": "internal/agents"}}`
	tcs, prose := ExtractLeakedClientToolCalls(content)
	if len(tcs) != 1 || tcs[0].Function.Name != "list_files" {
		t.Fatalf("got ToolCalls=%+v", tcs)
	}
	if strings.Contains(prose, "list_files") {
		t.Fatalf("prose should not contain tool JSON: %q", prose)
	}
}

func TestNormalizeToolDeclaringCompletion_wrapsProse(t *testing.T) {
	raw := []byte(`{"choices":[{"message":{"role":"assistant","content":"Hello"},"finish_reason":"stop"}]}`)
	tools := []map[string]interface{}{
		{"function": map[string]interface{}{"name": "attempt_completion"}},
	}
	Out := NormalizeToolDeclaringCompletion(raw, tools, false)
	var Resp map[string]interface{}
	if err := json.Unmarshal(Out, &Resp); err != nil {
		t.Fatal(err)
	}
	choices := Resp["choices"].([]interface{})
	choice := choices[0].(map[string]interface{})
	if choice["finish_reason"] != "tool_calls" {
		t.Fatalf("finish_reason=%v", choice["finish_reason"])
	}
	msg := choice["message"].(map[string]interface{})
	tcs := msg["tool_calls"].([]interface{})
	if len(tcs) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(tcs))
	}
}

func TestNormalizeToolDeclaringCompletion_stripsWriteAfterCompleted(t *testing.T) {
	Args, _ := json.Marshal(map[string]string{"path": "chiste.md", "content": "body"})
	raw, _ := json.Marshal(map[string]interface{}{
		"choices": []map[string]interface{}{{
			"message": map[string]interface{}{
				"role": "assistant",
				"tool_calls": []map[string]interface{}{{
					"id": "1", "type": "function",
					"function": map[string]interface{}{
						"name":      "write_to_file",
						"arguments": string(Args),
					},
				}},
			},
			"finish_reason": "tool_calls",
		}},
	})
	tools := []map[string]interface{}{
		{"function": map[string]interface{}{"name": "write_to_file"}},
		{"function": map[string]interface{}{"name": "attempt_completion"}},
	}
	Out := NormalizeToolDeclaringCompletion(raw, tools, true)
	var Resp map[string]interface{}
	_ = json.Unmarshal(Out, &Resp)
	choices := Resp["choices"].([]interface{})
	choice := choices[0].(map[string]interface{})
	msg := choice["message"].(map[string]interface{})
	rawTCs, ok := msg["tool_calls"].([]interface{})
	if !ok || len(rawTCs) != 1 {
		t.Fatalf("expected completion tool after stripping write, got %v", msg["tool_calls"])
	}
	tc := rawTCs[0].(map[string]interface{})
	fn := tc["function"].(map[string]interface{})
	if fn["name"] != "attempt_completion" {
		t.Fatalf("expected attempt_completion, got %v", fn["name"])
	}
}

func TestStripClientFileMutationToolCalls(t *testing.T) {
	tcs := []schema.ToolCall{{
		Function: schema.FunctionCall{Name: "write_to_file", Arguments: `{"content":"hello"}`},
	}}
	Out, content := StripClientFileMutationToolCalls(tcs, "")
	if len(Out) != 0 || content != "hello" {
		t.Fatalf("got calls=%+v content=%q", Out, content)
	}
}

func TestCompletionArgKey(t *testing.T) {
	t.Run("no schema falls back to result", func(t *testing.T) {
		tools := []map[string]interface{}{{"function": map[string]interface{}{"name": "attempt_completion"}}}
		if got := CompletionArgKey(tools, "attempt_completion"); got != "result" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("schema with custom key uses that key", func(t *testing.T) {
		tools := []map[string]interface{}{
			{"function": map[string]interface{}{
				"name": "final_answer",
				"parameters": map[string]interface{}{
					"properties": map[string]interface{}{
						"final_answer": map[string]interface{}{"type": "string"},
					},
				},
			}},
		}
		if got := CompletionArgKey(tools, "final_answer"); got != "final_answer" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("skips non-matching tool", func(t *testing.T) {
		tools := []map[string]interface{}{
			{"function": map[string]interface{}{"name": "read_file"}},
		}
		if got := CompletionArgKey(tools, "attempt_completion"); got != "result" {
			t.Fatalf("got %q", got)
		}
	})
}

func TestNormalizeToolDeclaringCompletion_fillsEmptyArgs(t *testing.T) {
	raw, _ := json.Marshal(map[string]interface{}{
		"choices": []map[string]interface{}{{
			"message": map[string]interface{}{
				"role":    "assistant",
				"content": "Hola, soy Code Assistant",
				"tool_calls": []map[string]interface{}{{
					"id":   "c1",
					"type": "function",
					"function": map[string]interface{}{
						"name":      "attempt_completion",
						"arguments": "{}",
					},
				}},
			},
		}},
	})
	tools := []map[string]interface{}{
		{"function": map[string]interface{}{"name": "attempt_completion"}},
	}
	Out := NormalizeToolDeclaringCompletion(raw, tools, false)
	var Resp map[string]interface{}
	if err := json.Unmarshal(Out, &Resp); err != nil {
		t.Fatal(err)
	}
	choice := Resp["choices"].([]interface{})[0].(map[string]interface{})
	msg := choice["message"].(map[string]interface{})
	tcs := msg["tool_calls"].([]interface{})
	if len(tcs) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(tcs))
	}
	fn := tcs[0].(map[string]interface{})["function"].(map[string]interface{})
	var Args map[string]string
	if err := json.Unmarshal([]byte(fn["arguments"].(string)), &Args); err != nil {
		t.Fatal(err)
	}
	if Args["result"] == "" {
		t.Fatalf("expected filled result, got %+v", Args)
	}
}

func TestNormalizeToolDeclaringCompletion_preservesNonEmptyArgs(t *testing.T) {
	raw, _ := json.Marshal(map[string]interface{}{
		"choices": []map[string]interface{}{{
			"message": map[string]interface{}{
				"role":    "assistant",
				"content": "",
				"tool_calls": []map[string]interface{}{{
					"id":   "c1",
					"type": "function",
					"function": map[string]interface{}{
						"name":      "attempt_completion",
						"arguments": `{"result":"explicit answer"}`,
					},
				}},
			},
		}},
	})
	tools := []map[string]interface{}{
		{"function": map[string]interface{}{"name": "attempt_completion"}},
	}
	Out := NormalizeToolDeclaringCompletion(raw, tools, false)
	var Resp map[string]interface{}
	_ = json.Unmarshal(Out, &Resp)
	tc := Resp["choices"].([]interface{})[0].(map[string]interface{})["message"].(map[string]interface{})["tool_calls"].([]interface{})[0].(map[string]interface{})
	Args := tc["function"].(map[string]interface{})["arguments"].(string)
	if Args != `{"result":"explicit answer"}` {
		t.Fatalf("Args altered: %s", Args)
	}
}

func TestNormalizeToolDeclaringCompletion_stripsWriteAfterCompletedAndCompletes(t *testing.T) {
	// The transcript: client already wrote a file. Upstream LLM emits
	// write_to_file again (loop). We must strip the write, then wrap the
	// remaining prose in attempt_completion.
	Args, _ := json.Marshal(map[string]string{"path": "chiste.md", "content": "body"})
	raw, _ := json.Marshal(map[string]interface{}{
		"choices": []map[string]interface{}{{
			"message": map[string]interface{}{
				"role":    "assistant",
				"content": "",
				"tool_calls": []map[string]interface{}{{
					"id":   "w1",
					"type": "function",
					"function": map[string]interface{}{
						"name":      "write_to_file",
						"arguments": string(Args),
					},
				}},
			},
		}},
	})
	tools := []map[string]interface{}{
		{"function": map[string]interface{}{"name": "write_to_file"}},
		{"function": map[string]interface{}{"name": "attempt_completion"}},
	}
	Out := NormalizeToolDeclaringCompletion(raw, tools, true)
	var Resp map[string]interface{}
	_ = json.Unmarshal(Out, &Resp)
	choice := Resp["choices"].([]interface{})[0].(map[string]interface{})
	if choice["finish_reason"] != "tool_calls" {
		t.Fatalf("finish_reason=%v", choice["finish_reason"])
	}
	msg := choice["message"].(map[string]interface{})
	tcs := msg["tool_calls"].([]interface{})
	if len(tcs) != 1 {
		t.Fatalf("expected 1 attempt_completion, got %d", len(tcs))
	}
	tc := tcs[0].(map[string]interface{})
	fn := tc["function"].(map[string]interface{})
	if fn["name"] != "attempt_completion" {
		t.Fatalf("name=%v want attempt_completion", fn["name"])
	}
}
