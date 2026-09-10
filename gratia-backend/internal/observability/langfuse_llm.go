package observability

import (
	"bytes"
	"encoding/json"
	"strings"
)

// PromptJSONFromChatMessages serializes OpenAI-style messages for Langfuse gen_ai.prompt.
func PromptJSONFromChatMessages(messages []map[string]interface{}) string {
	if len(messages) == 0 {
		return ""
	}
	b, err := json.Marshal(messages)
	if err != nil {
		return ""
	}
	return string(b)
}

// CompletionJSONFromChatResponse builds Langfuse output from a chat completion body.
func CompletionJSONFromChatResponse(body []byte) (completionJSON string, promptTokens, completionTokens int) {
	trimmed := bytes.TrimSpace(body)
	if bytes.HasPrefix(trimmed, []byte("data:")) || bytes.Contains(trimmed, []byte("\ndata:")) {
		return completionJSONFromSSE(body)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Role      string          `json:"role"`
				Content   string          `json:"content"`
				ToolCalls json.RawMessage `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", 0, 0
	}
	out := map[string]interface{}{}
	if len(parsed.Choices) > 0 {
		msg := parsed.Choices[0].Message
		out["role"] = msg.Role
		if msg.Content != "" {
			out["content"] = msg.Content
		}
		if len(msg.ToolCalls) > 0 {
			out["tool_calls"] = msg.ToolCalls
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens
	}
	return string(b), parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens
}

func completionJSONFromSSE(body []byte) (completionJSON string, promptTokens, completionTokens int) {
	var content strings.Builder
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			content.WriteString(chunk.Choices[0].Delta.Content)
		}
		if chunk.Usage != nil && (chunk.Usage.PromptTokens > 0 || chunk.Usage.CompletionTokens > 0) {
			promptTokens = chunk.Usage.PromptTokens
			completionTokens = chunk.Usage.CompletionTokens
		}
	}
	if content.Len() == 0 {
		return "", promptTokens, completionTokens
	}
	out, err := json.Marshal(map[string]interface{}{
		"role":    "assistant",
		"content": content.String(),
	})
	if err != nil {
		return content.String(), promptTokens, completionTokens
	}
	return string(out), promptTokens, completionTokens
}

// PromptJSONFromChatRequestBody extracts messages[] from an OpenAI chat request body.
func PromptJSONFromChatRequestBody(body []byte) string {
	var payload struct {
		Messages []map[string]interface{} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || len(payload.Messages) == 0 {
		return ""
	}
	return PromptJSONFromChatMessages(payload.Messages)
}
