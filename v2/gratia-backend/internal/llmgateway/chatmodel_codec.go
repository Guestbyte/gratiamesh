package llmgateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"gratia/internal/chatmedia"

	"github.com/cloudwego/eino/schema"
)

// chatmodel_codec.go holds the wire-format helpers shared by the
// Generate (chatmodel.go) and Stream (chatmodel_stream.go) entry points:
//   - request building (eino → OpenAI/Bifrost JSON)
//   - non-streaming response parsing
//
// Anything that touches "what we send/receive on the wire" lives here so
// a future Bifrost contract bump only edits one file.

// toChatRequest converts the eino message list into the ChatRequest that
// Bifrost expects, attaching tool descriptors and temperature in the
// Config bag (Bifrost merges Config into the OpenAI provider params).
func (m *BifrostChatModel) toChatRequest(input []*schema.Message, stream bool) ChatRequest {
	messages := make([]ChatMessage, 0, len(input))
	for _, msg := range input {
		messages = append(messages, ChatMessage{
			Role:    string(msg.Role),
			Content: einoMessageContent(msg),
		})
	}

	req := ChatRequest{
		Model:    m.modelID,
		Messages: messages,
		Stream:   stream,
	}

	if len(m.tools) > 0 || m.setTemp {
		cfg := map[string]interface{}{}
		if len(m.tools) > 0 {
			tools := make([]map[string]interface{}, 0, len(m.tools))
			for _, t := range m.tools {
				tools = append(tools, map[string]interface{}{
					"type":     "function",
					"function": t,
				})
			}
			cfg["tools"] = tools
		}
		if m.setTemp {
			cfg["temperature"] = m.temperature
		}
		req.Config = cfg
	}

	return req
}

// einoMessageContent picks the right OpenAI content shape for a message.
// Multimodal user inputs (text + images) get the structured-parts form
// via chatmedia; everything else falls back to the plain string field.
func einoMessageContent(msg *schema.Message) interface{} {
	if msg == nil {
		return ""
	}
	if len(msg.UserInputMultiContent) > 0 {
		if parts := chatmedia.EinoPartsToOpenAI(msg.UserInputMultiContent); len(parts) > 0 {
			return parts
		}
	}
	return msg.Content
}

// parseChatCompletion decodes a non-streaming Bifrost response. We take
// the first choice only; the tool_calls field round-trips verbatim
// because eino's schema.ToolCall already matches the OpenAI shape.
func parseChatCompletion(r io.Reader) (*schema.Message, error) {
	var result struct {
		Choices []struct {
			Message struct {
				Role      string            `json:"role"`
				Content   string            `json:"content"`
				ToolCalls []schema.ToolCall `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}

	if err := json.NewDecoder(r).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode completion: %w", err)
	}
	if len(result.Choices) == 0 {
		return nil, errors.New("no choices in completion response")
	}

	msg := &schema.Message{
		Role:    schema.RoleType(result.Choices[0].Message.Role),
		Content: result.Choices[0].Message.Content,
	}
	if len(result.Choices[0].Message.ToolCalls) > 0 {
		msg.ToolCalls = result.Choices[0].Message.ToolCalls
	}
	return msg, nil
}
