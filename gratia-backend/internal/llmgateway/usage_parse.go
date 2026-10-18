package llmgateway

import (
	"bytes"
	"encoding/json"
	"strings"
)

// ParseUsageFromChatBody extracts prompt/completion token counts from a
// Bifrost/OpenAI chat completion body (JSON or SSE).
func ParseUsageFromChatBody(body []byte) (promptTokens, completionTokens int32) {
	if len(body) == 0 {
		return 0, 0
	}
	trimmed := bytes.TrimSpace(body)
	if bytes.HasPrefix(trimmed, []byte("data:")) || bytes.Contains(trimmed, []byte("\ndata:")) {
		return parseUsageFromSSE(body)
	}
	return parseUsageJSON(trimmed)
}

func parseUsageFromSSE(body []byte) (promptTokens, completionTokens int32) {
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		p, c := parseUsageJSON([]byte(data))
		if p > 0 || c > 0 {
			promptTokens, completionTokens = p, c
		}
	}
	return promptTokens, completionTokens
}

func parseUsageJSON(b []byte) (promptTokens, completionTokens int32) {
	var parsed struct {
		Usage *struct {
			PromptTokens     int32 `json:"prompt_tokens"`
			CompletionTokens int32 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(b, &parsed); err != nil || parsed.Usage == nil {
		return 0, 0
	}
	return parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens
}
