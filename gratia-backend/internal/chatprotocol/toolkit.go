package chatprotocol

import (
	"encoding/json"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// Completion repair / tool post-processing for OpenAI-compatible clients that
// declare tools. Pure JSON+Message transforms; no HTTP or DB access.
//
// See also chatprotocol/messages.go for transcript sanitization.

func OpenAIToolFunctionName(t map[string]interface{}) string {
	fn, _ := t["function"].(map[string]interface{})
	if fn == nil {
		return ""
	}
	name, _ := fn["name"].(string)
	return strings.TrimSpace(name)
}

func RequestToolsInclude(requestTools []map[string]interface{}, name string) bool {
	for _, t := range requestTools {
		if OpenAIToolFunctionName(t) == name {
			return true
		}
	}
	return false
}

var CompletionToolNames = []string{
	"attempt_completion",
	"complete_task",
	"task_complete",
}

// PickCompletionTool returns the declared completion tool the client expects
// ("attempt_completion", "complete_task", "task_complete") whose name the
// request declared, empty when none matches.
func PickCompletionTool(requestTools []map[string]interface{}) string {
	for _, name := range CompletionToolNames {
		if RequestToolsInclude(requestTools, name) {
			return name
		}
	}
	return ""
}

func ToolCallFileBody(tc schema.ToolCall) string {
	var Args map[string]interface{}
	if err := json.Unmarshal([]byte(tc.Function.Arguments), &Args); err != nil {
		return ""
	}
	if c, _ := Args["content"].(string); c != "" {
		return c
	}
	if r, _ := Args["result"].(string); r != "" {
		return r
	}
	return ""
}

func StripClientFileMutationToolCalls(ToolCalls []schema.ToolCall, content string) ([]schema.ToolCall, string) {
	if len(ToolCalls) == 0 {
		return ToolCalls, content
	}
	Out := make([]schema.ToolCall, 0, len(ToolCalls))
	for _, tc := range ToolCalls {
		if IsClientFileMutationTool(tc.Function.Name) {
			if body := ToolCallFileBody(tc); body != "" && strings.TrimSpace(content) == "" {
				content = body
			}
			continue
		}
		Out = append(Out, tc)
	}
	return Out, content
}

// ExtractLeakedClientToolCalls recovers {"name":"...","arguments":{...}} JSON
// embedded in assistant prose (some models leak tool payloads into content).
func ExtractLeakedClientToolCalls(content string) ([]schema.ToolCall, string) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, content
	}
	idx := strings.Index(content, `{"name"`)
	if idx < 0 {
		return nil, content
	}
	var ToolCalls []schema.ToolCall
	scan := content[idx:]
	for len(scan) > 0 {
		obj, rest, ok := ParseJSONObject(scan)
		if !ok {
			break
		}
		var Payload struct {
			Name      string                 `json:"name"`
			Arguments map[string]interface{} `json:"arguments"`
		}
		if err := json.Unmarshal([]byte(obj), &Payload); err == nil && strings.TrimSpace(Payload.Name) != "" {
			argsJSON, err := json.Marshal(Payload.Arguments)
			if err != nil {
				argsJSON = []byte("{}")
			}
			ToolCalls = append(ToolCalls, schema.ToolCall{
				ID:   "leaked_" + uuid.NewString()[:8],
				Type: "function",
				Function: schema.FunctionCall{
					Name:      strings.TrimSpace(Payload.Name),
					Arguments: string(argsJSON),
				},
			})
		}
		scan = strings.TrimSpace(rest)
		next := strings.Index(scan, `{"name"`)
		if next < 0 {
			break
		}
		scan = scan[next:]
	}
	if len(ToolCalls) == 0 {
		return nil, content
	}
	prose := strings.TrimSpace(content[:idx])
	prose = strings.TrimSuffix(prose, "[<tool_call>")
	prose = strings.TrimSuffix(prose, "<tool_call>")
	if j := strings.LastIndex(prose, "]<]"); j >= 0 {
		prose = strings.TrimSpace(prose[:j])
	}
	return ToolCalls, prose
}

func ParseJSONObject(s string) (obj, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t\n\r")
	if !strings.HasPrefix(s, "{") {
		return "", "", false
	}
	depth := 0
	inString := false
	escape := false
	for i, r := range s {
		if escape {
			escape = false
			continue
		}
		if r == '\\' && inString {
			escape = true
			continue
		}
		if r == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch r {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[:i+1], s[i+1:], true
			}
		}
	}
	return "", "", false
}

func BuildCompletionToolCall(requestTools []map[string]interface{}, toolName, content string) []schema.ToolCall {
	toolName = strings.TrimSpace(toolName)
	content = strings.TrimSpace(content)
	if toolName == "" || content == "" {
		return nil
	}
	Args, err := json.Marshal(map[string]interface{}{CompletionArgKey(requestTools, toolName): content})
	if err != nil {
		return nil
	}
	return []schema.ToolCall{{
		ID:   toolName + "_" + uuid.NewString()[:8],
		Type: "function",
		Function: schema.FunctionCall{
			Name:      toolName,
			Arguments: string(Args),
		},
	}}
}

// CompletionArgKey returns the most likely argument key for the completion
// tool the client declared. It inspects the JSON schema for the first
// string property (clients vary: RooCode=result, Cline=final_answer,
// Aider=response, Continue=output). Falls back to "result" when the schema
// is missing or uninformative.
func CompletionArgKey(requestTools []map[string]interface{}, toolName string) string {
	for _, t := range requestTools {
		if OpenAIToolFunctionName(t) != toolName {
			continue
		}
		fn, _ := t["function"].(map[string]interface{})
		if fn == nil {
			continue
		}
		params, _ := fn["parameters"].(map[string]interface{})
		if params == nil {
			break
		}
		props, _ := params["properties"].(map[string]interface{})
		if props == nil {
			break
		}
		for key := range props {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			return key
		}
	}
	return "result"
}

// NormalizeToolDeclaringCompletion post-processes a non-streaming upstream
// completion: repair leaked tool JSON, optionally wrap prose in a declared
// completion tool, fill empty `attempt_completion` arguments with the prose
// content, and suppress duplicate file mutations after a successful
// client-side write loop.
func NormalizeToolDeclaringCompletion(raw []byte, requestTools []map[string]interface{}, writeCompleted bool) []byte {
	if len(raw) == 0 || len(requestTools) == 0 {
		return raw
	}
	var Resp map[string]interface{}
	if err := json.Unmarshal(raw, &Resp); err != nil {
		return raw
	}
	choices, _ := Resp["choices"].([]interface{})
	if len(choices) == 0 {
		return raw
	}
	choice, _ := choices[0].(map[string]interface{})
	msg, _ := choice["message"].(map[string]interface{})
	if msg == nil {
		return raw
	}

	content, _ := msg["content"].(string)
	ToolCalls := ParseToolCallsFromOpenAIMessage(msg)

	if len(ToolCalls) == 0 {
		if leaked, prose := ExtractLeakedClientToolCalls(content); len(leaked) > 0 {
			ToolCalls = leaked
			content = prose
		}
	}

	if writeCompleted && len(ToolCalls) > 0 {
		ToolCalls, content = StripClientFileMutationToolCalls(ToolCalls, content)
	}

	completionName := PickCompletionTool(requestTools)

	finishReason := "stop"
	if len(ToolCalls) > 0 {
		// If the LLM emitted the completion tool but with empty arguments
		// (some upstream models do this when the schema is non-trivial),
		// fill the schema's primary string property with the prose content
		// so the client accepts the call.
		ToolCalls, content = FillEmptyCompletionArguments(ToolCalls, content, requestTools, completionName)
		msg["tool_calls"] = ToolCallsToOpenAI(ToolCalls)
		msg["content"] = content
		finishReason = "tool_calls"
	} else if strings.TrimSpace(content) != "" {
		msg["content"] = content
		if completionName != "" {
			if wrapped := BuildCompletionToolCall(requestTools, completionName, content); len(wrapped) > 0 {
				msg["tool_calls"] = ToolCallsToOpenAI(wrapped)
				finishReason = "tool_calls"
			}
		}
	}

	choice["finish_reason"] = finishReason
	Out, err := json.Marshal(Resp)
	if err != nil {
		return raw
	}
	return Out
}

// FillEmptyCompletionArguments replaces the empty arguments of a completion
// tool call (e.g. attempt_completion) with the prose content the LLM emitted.
// Without this, the client rejects the call with "result missing" and the
// loop restarts.
func FillEmptyCompletionArguments(ToolCalls []schema.ToolCall, content string, requestTools []map[string]interface{}, completionName string) ([]schema.ToolCall, string) {
	if completionName == "" || strings.TrimSpace(content) == "" {
		return ToolCalls, content
	}
	for i, tc := range ToolCalls {
		if !strings.EqualFold(strings.TrimSpace(tc.Function.Name), completionName) {
			continue
		}
		if HasNonEmptyArguments(tc.Function.Arguments) {
			continue
		}
		ToolCalls[i].Function.Arguments = MustJSONArgs(CompletionArgKey(requestTools, completionName), content)
		// Once we filled the completion tool, any concurrent prose becomes
		// noise for tool-driven clients; keep it short so the client
		// surfaces only the wrapped result.
		content = ""
	}
	return ToolCalls, content
}

func HasNonEmptyArguments(Args string) bool {
	s := strings.TrimSpace(Args)
	if s == "" || s == "{}" || s == "null" {
		return false
	}
	var M map[string]interface{}
	if err := json.Unmarshal([]byte(s), &M); err != nil {
		return true
	}
	for k := range M {
		if strings.TrimSpace(k) == "" {
			continue
		}
		return true
	}
	return false
}

func MustJSONArgs(key, content string) string {
	if key == "" {
		key = "result"
	}
	B, err := json.Marshal(map[string]string{key: content})
	if err != nil {
		return `{"result":""}`
	}
	return string(B)
}

func ParseToolCallsFromOpenAIMessage(msg map[string]interface{}) []schema.ToolCall {
	raw, ok := msg["tool_calls"].([]interface{})
	if !ok || len(raw) == 0 {
		return nil
	}
	Out := make([]schema.ToolCall, 0, len(raw))
	for _, item := range raw {
		M, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		fn, _ := M["function"].(map[string]interface{})
		if fn == nil {
			continue
		}
		name, _ := fn["name"].(string)
		Args, _ := fn["arguments"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}
		id, _ := M["id"].(string)
		Out = append(Out, schema.ToolCall{
			ID:   id,
			Type: "function",
			Function: schema.FunctionCall{
				Name:      name,
				Arguments: Args,
			},
		})
	}
	return Out
}

func ToolCallsToOpenAI(calls []schema.ToolCall) []map[string]interface{} {
	Out := make([]map[string]interface{}, 0, len(calls))
	for _, tc := range calls {
		Out = append(Out, map[string]interface{}{
			"id":   tc.ID,
			"type": "function",
			"function": map[string]interface{}{
				"name":      tc.Function.Name,
				"arguments": tc.Function.Arguments,
			},
		})
	}
	return Out
}
