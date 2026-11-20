package responses

import (
	"encoding/json"
	"strings"

	"gratia/internal/agentrun"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
)

// UsageBlock is the OpenAI Responses usage object.
type UsageBlock struct {
	InputTokens  int32 `json:"input_tokens"`
	OutputTokens int32 `json:"output_tokens"`
	TotalTokens  int32 `json:"total_tokens"`
}

// ResponseObject is the non-streaming Responses API payload returned to clients.
type ResponseObject struct {
	ID      string           `json:"id"`
	Object  string           `json:"object"`
	Status  string           `json:"status"`
	Model   string           `json:"model"`
	Output  []map[string]any `json:"output"`
	Usage   UsageBlock       `json:"usage"`
	Created int64            `json:"created_at,omitempty"`
	Gratia  any              `json:"gratia,omitempty"`
}

// MarshalAgentResponse builds a completed Response from an agent run.
func MarshalAgentResponse(publicID, publicModel string, result agentrun.Result, usageAcc *llmgateway.UsageAccumulator) ([]byte, error) {
	if usageAcc == nil {
		usageAcc = &llmgateway.UsageAccumulator{}
	}
	content := ""
	var toolCalls []schema.ToolCall
	if result.Message != nil {
		content = result.Message.Content
		if len(result.Message.ToolCalls) > 0 {
			toolCalls = result.Message.ToolCalls
		}
	}
	if len(result.ToolCalls) > 0 {
		toolCalls = result.ToolCalls
	}

	output := make([]map[string]any, 0, 1+len(toolCalls))
	if strings.TrimSpace(content) != "" {
		output = append(output, map[string]any{
			"type": "message",
			"role": "assistant",
			"content": []map[string]any{{
				"type": "output_text",
				"text": content,
			}},
		})
	}
	for _, tc := range toolCalls {
		output = append(output, map[string]any{
			"type":      "function_call",
			"call_id":   tc.ID,
			"name":      tc.Function.Name,
			"arguments": tc.Function.Arguments,
		})
	}
	obj := ResponseObject{
		ID:     publicID,
		Object: "response",
		Status: "completed",
		Model:  publicModel,
		Output: output,
		Usage: UsageBlock{
			InputTokens:  usageAcc.PromptTokens,
			OutputTokens: usageAcc.CompletionTokens,
			TotalTokens:  usageAcc.PromptTokens + usageAcc.CompletionTokens,
		},
	}
	if ext := agentrun.BuildGratiaExtension(result); ext != nil {
		obj.Gratia = ext
	}
	return json.Marshal(obj)
}

// OutputPreview extracts assistant text from a Response JSON body.
func OutputPreview(body []byte) string {
	var resp struct {
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return ""
	}
	var b strings.Builder
	for _, item := range resp.Output {
		if item.Type != "message" {
			continue
		}
		for _, c := range item.Content {
			if c.Type == "output_text" {
				b.WriteString(c.Text)
			}
		}
	}
	return truncatePreview(b.String(), 600)
}

// ParseUsageFromResponseBody reads usage from a completed Responses JSON body.
func ParseUsageFromResponseBody(body []byte) (in, out int32) {
	var resp struct {
		Usage UsageBlock `json:"usage"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return 0, 0
	}
	return resp.Usage.InputTokens, resp.Usage.OutputTokens
}

// ParseUsageFromStreamEvent extracts usage from response.completed SSE JSON.
func ParseUsageFromStreamEvent(data []byte) (in, out int32) {
	var evt struct {
		Type     string     `json:"type"`
		Response struct {
			Usage UsageBlock `json:"usage"`
		} `json:"response"`
	}
	if json.Unmarshal(data, &evt) != nil {
		return 0, 0
	}
	if evt.Type != "response.completed" {
		return 0, 0
	}
	return evt.Response.Usage.InputTokens, evt.Response.Usage.OutputTokens
}
