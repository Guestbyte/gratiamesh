package llmgateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"gratia/internal/chatmedia"

	"github.com/cloudwego/eino/schema"
)

// ErrUpstreamEmptyCompletion is returned when the provider answers with
// finish_reason=error and no content/tool_calls (seen with OpenRouter/Gemini
// under tool-heavy prompts). Callers should treat it as a retryable upstream fault.
var ErrUpstreamEmptyCompletion = errors.New("upstream completion finish_reason=error (empty message)")

// ErrNoChoices is returned when the completion JSON has an empty choices array.
var ErrNoChoices = errors.New("no choices in completion response")

type chatCompletionParse struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Role      string            `json:"role"`
			Content   string            `json:"content"`
			ToolCalls []schema.ToolCall `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int32 `json:"prompt_tokens"`
		CompletionTokens int32 `json:"completion_tokens"`
	} `json:"usage"`
}

// chatmodel_codec.go holds the wire-format helpers shared by the
// Generate (chatmodel.go) and Stream (chatmodel_stream.go) entry points:
//   - request building (eino → OpenAI/Bifrost JSON)
//   - non-streaming response parsing
//
// Anything that touches "what we send/receive on the wire" lives here so
// a future Bifrost contract bump only edits one file.

// toChatRequest converts the eino message list into the ChatRequest that
// Bifrost expects. Tools and temperature are top-level OpenAI fields;
// Bifrost does not honor tools nested under config.
//
// Tool messages require both `tool_call_id` (from the originating
// assistant tool_call.id) AND `name` (the function name). Without these
// OpenAI-compatible gateways (and therefore Bifrost) reject the message
// with 400. Eino populates them on schema.Message when the ADK runner
// wires a tool response back to the model; we just forward them.
//
// Assistant turns that produced tool_calls are also forwarded (with
// tool_calls and their id/name) so the upstream model can match the
// tool_call_id on the following tool message.
// ErrNoChatModel is returned when a nil *BifrostChatModel reaches
// Generate/Stream. BuildChatModel returns nil when the agent has no LLM
// linked (or it is disabled); without this guard the nil receiver would
// panic dereferencing modelID instead of surfacing a clean error.
var ErrNoChatModel = errors.New("agent has no chat model configured (no enabled LLM linked)")

// toChatRequest builds the wire request. Nil-safe: a nil model yields an
// empty request so Generate/Stream can report ErrNoChatModel instead of
// panicking on the receiver.
func (m *BifrostChatModel) toChatRequest(input []*schema.Message, stream bool) ChatRequest {
	if m == nil {
		return ChatRequest{}
	}
	messages := make([]ChatMessage, 0, len(input))
	for _, msg := range input {
		cm := ChatMessage{
			Role:    string(msg.Role),
			Content: einoMessageContent(msg),
		}
		switch msg.Role {
		case schema.Tool:
			cm.ToolCallID = msg.ToolCallID
			cm.Name = msg.Name
		case schema.Assistant:
			if len(msg.ToolCalls) > 0 {
				calls := make([]map[string]interface{}, 0, len(msg.ToolCalls))
				for _, tc := range msg.ToolCalls {
					if tc.ID == "" {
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
					cm.ToolCalls = calls
				}
			}
		}
		messages = append(messages, cm)
	}

	req := ChatRequest{
		Model:    m.modelID,
		Messages: messages,
		Stream:   stream,
	}

	if len(m.tools) > 0 {
		tools := make([]map[string]interface{}, 0, len(m.tools))
		for _, t := range m.tools {
			fn, err := toolInfoToOpenAIFunction(t)
			if err != nil {
				continue
			}
			tools = append(tools, map[string]interface{}{
				"type":     "function",
				"function": fn,
			})
		}
		req.Tools = tools
		// toolChoice defaults to "auto" but may be overridden per-model
		// (router ADK uses "required" to force delegation).
		choice := m.toolChoice
		if choice == "" {
			choice = "auto"
		}
		req.ToolChoice = choice
	}
	if m.setTemp {
		t := m.temperature
		req.Temperature = &t
	}
	if m.setReasoning {
		reasoning := m.reasoning
		if reasoning.MaxTokens != nil {
			maxTokens := *reasoning.MaxTokens
			reasoning.MaxTokens = &maxTokens
		}
		req.Reasoning = &reasoning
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
const maxChatCompletionBodyBytes = 16 << 20

func parseChatCompletion(r io.Reader) (*schema.Message, int32, int32, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxChatCompletionBodyBytes+1))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("read completion: %w", err)
	}
	if len(raw) > maxChatCompletionBodyBytes {
		return nil, 0, 0, fmt.Errorf("completion response exceeds the 16 MiB limit")
	}
	return parseChatCompletionBytes(raw)
}

func parseChatCompletionBytes(raw []byte) (*schema.Message, int32, int32, error) {
	var result chatCompletionParse
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, 0, 0, fmt.Errorf("decode completion: %w", err)
	}
	if len(result.Choices) == 0 {
		return nil, 0, 0, ErrNoChoices
	}

	choice := result.Choices[0]
	// OpenRouter/Gemini occasionally returns finish_reason=error with an empty
	// message when tools are present. Treat that as a hard failure so callers
	// do not surface a blank assistant reply as success.
	if strings.EqualFold(strings.TrimSpace(choice.FinishReason), "error") &&
		len(choice.Message.ToolCalls) == 0 &&
		strings.TrimSpace(choice.Message.Content) == "" {
		return nil, 0, 0, ErrUpstreamEmptyCompletion
	}

	msg := &schema.Message{
		Role:    schema.RoleType(choice.Message.Role),
		Content: choice.Message.Content,
	}
	if len(choice.Message.ToolCalls) > 0 {
		msg.ToolCalls = choice.Message.ToolCalls
	}
	var prompt, completion int32
	if result.Usage != nil {
		prompt, completion = result.Usage.PromptTokens, result.Usage.CompletionTokens
	} else {
		prompt, completion = ParseUsageFromChatBody(raw)
	}
	return msg, prompt, completion, nil
}

func toolInfoToOpenAIFunction(t *schema.ToolInfo) (map[string]interface{}, error) {
	if t == nil {
		return nil, errors.New("nil tool info")
	}
	fn := map[string]interface{}{
		"name":        t.Name,
		"description": t.Desc,
	}
	if t.ParamsOneOf != nil {
		js, err := t.ParamsOneOf.ToJSONSchema()
		if err != nil {
			return nil, err
		}
		b, err := json.Marshal(js)
		if err != nil {
			return nil, err
		}
		var params map[string]interface{}
		if err := json.Unmarshal(b, &params); err != nil {
			return nil, err
		}
		fn["parameters"] = params
	} else {
		fn["parameters"] = map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		}
	}
	return fn, nil
}
