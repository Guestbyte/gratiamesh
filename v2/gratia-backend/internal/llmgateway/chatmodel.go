package llmgateway

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// BifrostChatModel implements eino's ToolCallingChatModel interface using Bifrost as the backend.
type BifrostChatModel struct {
	gateway Gateway
	modelID string
	tools   []*schema.ToolInfo
}

// NewBifrostChatModel creates a chat model backed by Bifrost.
func NewBifrostChatModel(gateway Gateway, modelID string) *BifrostChatModel {
	return &BifrostChatModel{
		gateway: gateway,
		modelID: modelID,
	}
}

// Generate implements model.BaseChatModel — non-streaming call to Bifrost.
func (m *BifrostChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	req := m.toChatRequest(input, false)

	body, err := m.gateway.ChatCompletions(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("bifrost generate: %w", err)
	}
	defer body.Close()

	return parseChatCompletion(body)
}

// Stream implements model.BaseChatModel — streaming call to Bifrost via SSE.
func (m *BifrostChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	req := m.toChatRequest(input, true)

	body, err := m.gateway.ChatCompletions(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("bifrost stream: %w", err)
	}

	reader, writer := schema.Pipe[*schema.Message](1)

	go func() {
		defer body.Close()
		defer writer.Close()

		scanner := bufio.NewScanner(body)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				break
			}

			var chunk struct {
				Choices []struct {
					Delta struct {
						Role    string `json:"role"`
						Content string `json:"content"`
					} `json:"delta"`
				} `json:"choices"`
			}
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue
			}
			if len(chunk.Choices) == 0 {
				continue
			}

			msg := &schema.Message{
				Role:    schema.Assistant,
				Content: chunk.Choices[0].Delta.Content,
			}
			if chunk.Choices[0].Delta.Role != "" {
				msg.Role = schema.RoleType(chunk.Choices[0].Delta.Role)
			}

			if writer.Send(msg, nil) {
				return
			}
		}
	}()

	return reader, nil
}

// WithTools implements model.ToolCallingChatModel — returns a new instance with tools bound.
func (m *BifrostChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if len(tools) == 0 {
		return m, nil
	}
	return &BifrostChatModel{
		gateway: m.gateway,
		modelID: m.modelID,
		tools:   tools,
	}, nil
}

func (m *BifrostChatModel) toChatRequest(input []*schema.Message, stream bool) ChatRequest {
	messages := make([]ChatMessage, 0, len(input))
	for _, msg := range input {
		messages = append(messages, ChatMessage{
			Role:    string(msg.Role),
			Content: msg.Content,
		})
	}

	req := ChatRequest{
		Model:    m.modelID,
		Messages: messages,
		Stream:   stream,
	}

	if len(m.tools) > 0 {
		tools := make([]map[string]interface{}, 0, len(m.tools))
		for _, t := range m.tools {
			tools = append(tools, map[string]interface{}{
				"type":     "function",
				"function": t,
			})
		}
		req.Config = map[string]interface{}{
			"tools": tools,
		}
	}

	return req
}

func parseChatCompletion(r io.Reader) (*schema.Message, error) {
	var result struct {
		Choices []struct {
			Message struct {
				Role       string            `json:"role"`
				Content    string            `json:"content"`
				ToolCalls  []schema.ToolCall `json:"tool_calls"`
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
