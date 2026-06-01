package llmgateway

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"runtime/debug"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// Stream implements model.BaseChatModel using Bifrost's SSE endpoint.
// Each "data: {…}" line becomes one *schema.Message containing the
// delta. The reader closes when:
//   - the upstream emits "data: [DONE]",
//   - the gateway closes the body, or
//   - schema.Pipe consumer hangs up (writer.Send returns true).
//
// We swallow malformed/empty chunks rather than failing the whole stream:
// Bifrost occasionally emits keep-alive lines that don't parse.
func (m *BifrostChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	req := m.toChatRequest(input, true)

	body, err := m.gateway.ChatCompletions(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("bifrost stream: %w", err)
	}

	reader, writer := schema.Pipe[*schema.Message](1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[BifrostChatModel.Stream] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		defer body.Close()
		defer writer.Close()

		var lastPrompt, lastCompletion int32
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

			if p, c := parseUsageJSON([]byte(data)); p > 0 || c > 0 {
				lastPrompt, lastCompletion = p, c
			}

			msg, ok := decodeStreamChunk(data)
			if !ok {
				continue
			}
			if writer.Send(msg, nil) {
				return
			}
		}
		RecordUsage(ctx, lastPrompt, lastCompletion)
	}()

	return reader, nil
}

// decodeStreamChunk parses one OpenAI-style SSE chunk into a schema.Message.
// Returns (nil, false) for unparseable or empty chunks; the stream loop
// skips them.
func decodeStreamChunk(data string) (*schema.Message, bool) {
	var chunk struct {
		Choices []struct {
			Delta struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(data), &chunk); err != nil {
		return nil, false
	}
	if len(chunk.Choices) == 0 {
		return nil, false
	}
	msg := &schema.Message{
		Role:    schema.Assistant,
		Content: chunk.Choices[0].Delta.Content,
	}
	if chunk.Choices[0].Delta.Role != "" {
		msg.Role = schema.RoleType(chunk.Choices[0].Delta.Role)
	}
	return msg, true
}
