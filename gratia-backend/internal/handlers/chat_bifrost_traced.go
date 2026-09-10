package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"gratia/internal/llmgateway"
)

// invokeBifrostChat calls Bifrost with OpenTelemetry/Langfuse tracing enabled.
func invokeBifrostChat(ctx context.Context, upstreamBody []byte) ([]byte, int, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal(upstreamBody, &payload); err != nil {
		return nil, 0, fmt.Errorf("invalid chat payload: %w", err)
	}

	model, _ := payload["model"].(string)
	msgsRaw, _ := payload["messages"].([]interface{})
	messages := make([]llmgateway.ChatMessage, 0, len(msgsRaw))
	for _, item := range msgsRaw {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		role, _ := m["role"].(string)
		messages = append(messages, llmgateway.ChatMessage{
			Role:    role,
			Content: m["content"],
		})
	}

	stream, _ := payload["stream"].(bool)
	req := llmgateway.ChatRequest{
		Model:    model,
		Messages: messages,
		Stream:   stream,
	}

	client := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase())
	body, err := client.ChatCompletions(ctx, req)
	if err != nil {
		return nil, 0, err
	}
	defer body.Close()

	respBody, err := io.ReadAll(body)
	if err != nil {
		return nil, 0, err
	}
	return respBody, 200, nil
}
