package handlers

import (
	"encoding/json"
	"strings"

	"gratia/internal/chatmedia"
	"gratia/internal/db"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// Protocol helpers for OpenAI-compatible clients that declare tools in the
// request body (coding agents, assistants with mandatory tool_use, etc.).
// Selection is len(tools) > 0 — not User-Agent or client name.

// completionToolNames lists common "task done" tools across OpenAI-compatible
// agent clients. Used only when the upstream model returns prose instead of
// tool_calls and the client declared one of these tools.
var completionToolNames = []string{
	"attempt_completion",
	"complete_task",
	"task_complete",
}

func isClientFileMutationTool(name string) bool {
	switch strings.TrimSpace(name) {
	case "write_to_file", "apply_diff", "insert_content", "search_and_replace":
		return true
	default:
		return false
	}
}

func openAIToolFunctionName(t map[string]interface{}) string {
	fn, _ := t["function"].(map[string]interface{})
	if fn == nil {
		return ""
	}
	name, _ := fn["name"].(string)
	return strings.TrimSpace(name)
}

func requestToolsInclude(requestTools []map[string]interface{}, name string) bool {
	for _, t := range requestTools {
		if openAIToolFunctionName(t) == name {
			return true
		}
	}
	return false
}

func pickCompletionTool(requestTools []map[string]interface{}) string {
	for _, name := range completionToolNames {
		if requestToolsInclude(requestTools, name) {
			return name
		}
	}
	return ""
}

func toolCallFileBody(tc schema.ToolCall) string {
	var args map[string]interface{}
	if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
		return ""
	}
	if c, _ := args["content"].(string); c != "" {
		return c
	}
	if r, _ := args["result"].(string); r != "" {
		return r
	}
	return ""
}

func stripClientFileMutationToolCalls(toolCalls []schema.ToolCall, content string) ([]schema.ToolCall, string) {
	if len(toolCalls) == 0 {
		return toolCalls, content
	}
	out := make([]schema.ToolCall, 0, len(toolCalls))
	for _, tc := range toolCalls {
		if isClientFileMutationTool(tc.Function.Name) {
			if body := toolCallFileBody(tc); body != "" && strings.TrimSpace(content) == "" {
				content = body
			}
			continue
		}
		out = append(out, tc)
	}
	return out, content
}

// extractLeakedClientToolCalls recovers {"name":"...","arguments":{...}} JSON
// embedded in assistant prose (some models leak tool payloads into content).
func extractLeakedClientToolCalls(content string) ([]schema.ToolCall, string) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, content
	}
	idx := strings.Index(content, `{"name"`)
	if idx < 0 {
		return nil, content
	}
	var toolCalls []schema.ToolCall
	scan := content[idx:]
	for len(scan) > 0 {
		obj, rest, ok := parseJSONObject(scan)
		if !ok {
			break
		}
		var payload struct {
			Name      string                 `json:"name"`
			Arguments map[string]interface{} `json:"arguments"`
		}
		if err := json.Unmarshal([]byte(obj), &payload); err == nil && strings.TrimSpace(payload.Name) != "" {
			argsJSON, err := json.Marshal(payload.Arguments)
			if err != nil {
				argsJSON = []byte("{}")
			}
			toolCalls = append(toolCalls, schema.ToolCall{
				ID:   "leaked_" + uuid.NewString()[:8],
				Type: "function",
				Function: schema.FunctionCall{
					Name:      strings.TrimSpace(payload.Name),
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
	if len(toolCalls) == 0 {
		return nil, content
	}
	prose := strings.TrimSpace(content[:idx])
	prose = strings.TrimSuffix(prose, "[<tool_call>")
	prose = strings.TrimSuffix(prose, "<tool_call>")
	if j := strings.LastIndex(prose, "]<]"); j >= 0 {
		prose = strings.TrimSpace(prose[:j])
	}
	return toolCalls, prose
}

func parseJSONObject(s string) (obj, rest string, ok bool) {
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

func buildCompletionToolCall(requestTools []map[string]interface{}, toolName, content string) []schema.ToolCall {
	toolName = strings.TrimSpace(toolName)
	content = strings.TrimSpace(content)
	if toolName == "" || content == "" {
		return nil
	}
	args, err := json.Marshal(map[string]interface{}{completionArgKey(requestTools, toolName): content})
	if err != nil {
		return nil
	}
	return []schema.ToolCall{{
		ID:   toolName + "_" + uuid.NewString()[:8],
		Type: "function",
		Function: schema.FunctionCall{
			Name:      toolName,
			Arguments: string(args),
		},
	}}
}

// completionArgKey returns the most likely argument key for the completion
// tool the client declared. It inspects the JSON schema for the first
// string property (clients vary: RooCode=result, Cline=final_answer,
// Aider=response, Continue=output). Falls back to "result" when the schema
// is missing or uninformative.
func completionArgKey(requestTools []map[string]interface{}, toolName string) string {
	for _, t := range requestTools {
		if openAIToolFunctionName(t) != toolName {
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

// prepareToolDeclaringClientMessages sanitizes and compacts the transcript for
// tool-declaring clients. Returns nil when compaction yields an empty turn.
func prepareToolDeclaringClientMessages(raw []*schema.Message) []*schema.Message {
	messages := sanitizeOpenAIAgentMessages(raw)
	if compact := compactMessagesForToolDrivenClient(messages); len(compact) > 0 {
		return compact
	}
	return nil
}

func prependAgentSystemPrompt(agent db.GratiaAgent, messages []*schema.Message) []*schema.Message {
	if !agent.SystemPrompt.Valid {
		return messages
	}
	sys := strings.TrimSpace(agent.SystemPrompt.String)
	if sys == "" {
		return messages
	}
	if len(messages) > 0 && messages[0] != nil && messages[0].Role == schema.System &&
		strings.TrimSpace(messages[0].Content) == sys {
		return messages
	}
	return append([]*schema.Message{{Role: schema.System, Content: sys}}, messages...)
}

func openAISerializeMessages(msgs []*schema.Message) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(msgs))
	for _, m := range msgs {
		if m == nil {
			continue
		}
		om := map[string]interface{}{"role": string(m.Role)}
		if len(m.UserInputMultiContent) > 0 {
			if parts := chatmedia.EinoPartsToOpenAI(m.UserInputMultiContent); len(parts) > 0 {
				om["content"] = parts
			} else {
				om["content"] = m.Content
			}
		} else {
			om["content"] = m.Content
		}
		if len(m.ToolCalls) > 0 {
			calls := make([]map[string]interface{}, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				if strings.TrimSpace(tc.Function.Name) == "" {
					continue
				}
				calls = append(calls, map[string]interface{}{
					"id":   tc.ID,
					"type": "function",
					"function": map[string]interface{}{
						"name":      tc.Function.Name,
						"arguments": tc.Function.Arguments,
					},
				})
			}
			if len(calls) > 0 {
				om["tool_calls"] = calls
			}
		}
		if m.ToolCallID != "" {
			om["tool_call_id"] = m.ToolCallID
		}
		if m.Name != "" {
			om["name"] = m.Name
		}
		out = append(out, om)
	}
	return out
}

// normalizeToolDeclaringCompletion post-processes a non-streaming upstream
// completion: repair leaked tool JSON, optionally wrap prose in a declared
// completion tool, fill empty `attempt_completion` arguments with the prose
// content, and suppress duplicate file mutations after a successful
// client-side write loop.
func normalizeToolDeclaringCompletion(raw []byte, requestTools []map[string]interface{}, writeCompleted bool) []byte {
	if len(raw) == 0 || len(requestTools) == 0 {
		return raw
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return raw
	}
	choices, _ := resp["choices"].([]interface{})
	if len(choices) == 0 {
		return raw
	}
	choice, _ := choices[0].(map[string]interface{})
	msg, _ := choice["message"].(map[string]interface{})
	if msg == nil {
		return raw
	}

	content, _ := msg["content"].(string)
	toolCalls := parseToolCallsFromOpenAIMessage(msg)

	if len(toolCalls) == 0 {
		if leaked, prose := extractLeakedClientToolCalls(content); len(leaked) > 0 {
			toolCalls = leaked
			content = prose
		}
	}

	if writeCompleted && len(toolCalls) > 0 {
		toolCalls, content = stripClientFileMutationToolCalls(toolCalls, content)
	}

	completionName := pickCompletionTool(requestTools)

	finishReason := "stop"
	if len(toolCalls) > 0 {
		// If the LLM emitted the completion tool but with empty arguments
		// (some upstream models do this when the schema is non-trivial),
		// fill the schema's primary string property with the prose content
		// so the client accepts the call.
		toolCalls, content = fillEmptyCompletionArguments(toolCalls, content, requestTools, completionName)
		msg["tool_calls"] = toolCallsToOpenAI(toolCalls)
		msg["content"] = content
		finishReason = "tool_calls"
	} else if strings.TrimSpace(content) != "" {
		msg["content"] = content
		if completionName != "" {
			if wrapped := buildCompletionToolCall(requestTools, completionName, content); len(wrapped) > 0 {
				msg["tool_calls"] = toolCallsToOpenAI(wrapped)
				finishReason = "tool_calls"
			}
		}
	}

	choice["finish_reason"] = finishReason
	out, err := json.Marshal(resp)
	if err != nil {
		return raw
	}
	return out
}

// fillEmptyCompletionArguments replaces the empty arguments of a completion
// tool call (e.g. attempt_completion) with the prose content the LLM emitted.
// Without this, the client rejects the call with "result missing" and the
// loop restarts.
func fillEmptyCompletionArguments(toolCalls []schema.ToolCall, content string, requestTools []map[string]interface{}, completionName string) ([]schema.ToolCall, string) {
	if completionName == "" || strings.TrimSpace(content) == "" {
		return toolCalls, content
	}
	for i, tc := range toolCalls {
		if !strings.EqualFold(strings.TrimSpace(tc.Function.Name), completionName) {
			continue
		}
		if hasNonEmptyArguments(tc.Function.Arguments) {
			continue
		}
		toolCalls[i].Function.Arguments = mustJSONArgs(completionArgKey(requestTools, completionName), content)
		// Once we filled the completion tool, any concurrent prose becomes
		// noise for tool-driven clients; keep it short so the client
		// surfaces only the wrapped result.
		content = ""
	}
	return toolCalls, content
}

func hasNonEmptyArguments(args string) bool {
	s := strings.TrimSpace(args)
	if s == "" || s == "{}" || s == "null" {
		return false
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return true
	}
	for k := range m {
		if strings.TrimSpace(k) == "" {
			continue
		}
		return true
	}
	return false
}

func mustJSONArgs(key, content string) string {
	if key == "" {
		key = "result"
	}
	b, err := json.Marshal(map[string]string{key: content})
	if err != nil {
		return `{"result":""}`
	}
	return string(b)
}

func parseToolCallsFromOpenAIMessage(msg map[string]interface{}) []schema.ToolCall {
	raw, ok := msg["tool_calls"].([]interface{})
	if !ok || len(raw) == 0 {
		return nil
	}
	out := make([]schema.ToolCall, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		fn, _ := m["function"].(map[string]interface{})
		if fn == nil {
			continue
		}
		name, _ := fn["name"].(string)
		args, _ := fn["arguments"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}
		id, _ := m["id"].(string)
		out = append(out, schema.ToolCall{
			ID:   id,
			Type: "function",
			Function: schema.FunctionCall{
				Name:      name,
				Arguments: args,
			},
		})
	}
	return out
}

func toolCallsToOpenAI(calls []schema.ToolCall) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(calls))
	for _, tc := range calls {
		out = append(out, map[string]interface{}{
			"id":   tc.ID,
			"type": "function",
			"function": map[string]interface{}{
				"name":      tc.Function.Name,
				"arguments": tc.Function.Arguments,
			},
		})
	}
	return out
}
