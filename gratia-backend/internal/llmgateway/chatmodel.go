package llmgateway

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// chatmodel.go owns the eino BifrostChatModel type and the non-streaming
// Generate path. Streaming lives in chatmodel_stream.go and the
// request/response codec lives in chatmodel_codec.go.

// BifrostChatModel implements eino's ToolCallingChatModel interface using
// Bifrost as the backend. The "model id" carries provider + model name in
// the Bifrost-native format produced by BifrostModelID(provider, name).
type BifrostChatModel struct {
	gateway     Gateway
	modelID     string
	tools       []*schema.ToolInfo
	temperature float64
	setTemp     bool
	// reasoning, when setReasoning is true, is sent as the caller's reasoning
	// object or the resolved agent/LLM default.
	reasoning    ChatReasoning
	setReasoning bool
	// toolChoice, when non-empty, overrides the default "auto". The router
	// ADK sets this to "required" so the supervisor model always
	// delegates (rather than answering in prose). OpenAI's accepted
	// values: "auto", "required", "none", or {"type":"function","function":{"name":"..."}}.
	toolChoice string
	pool       *PoolExecutor
}

// NewBifrostChatModel creates a chat model backed by Bifrost. The model
// id is opaque to this type; whatever BifrostModelID produced must round-
// trip to the gateway unchanged.
func NewBifrostChatModel(gateway Gateway, modelID string) *BifrostChatModel {
	return &BifrostChatModel{
		gateway: gateway,
		modelID: modelID,
	}
}

// WithTemperature returns a copy that sends this temperature on each
// request, overriding any default the gateway would inject. Nil-safe so
// callers can chain it after BuildChatModel without a separate guard.
func (m *BifrostChatModel) WithTemperature(t float64) *BifrostChatModel {
	if m == nil {
		return nil
	}
	out := *m
	out.temperature = t
	out.setTemp = true
	return &out
}

// WithReasoning returns a copy that sends reasoning.effort on each request.
// Empty effort is ignored (callers should omit WithReasoning when Effective
// returns nil). Nil-safe for chaining.
func (m *BifrostChatModel) WithReasoning(effort string) *BifrostChatModel {
	if m == nil {
		return nil
	}
	v := strings.TrimSpace(effort)
	if v == "" {
		return m
	}
	return m.WithReasoningConfig(ChatReasoning{Effort: v})
}

// WithReasoningConfig returns a copy that sends the supplied reasoning object
// on each request, including an explicitly empty object from a caller.
func (m *BifrostChatModel) WithReasoningConfig(reasoning ChatReasoning) *BifrostChatModel {
	if m == nil {
		return nil
	}
	out := *m
	out.reasoning = reasoning
	if reasoning.MaxTokens != nil {
		maxTokens := *reasoning.MaxTokens
		out.reasoning.MaxTokens = &maxTokens
	}
	out.setReasoning = true
	return &out
}

// WithTools implements model.ToolCallingChatModel. Returns a NEW
// instance (immutable receiver) so multiple supervisors can bind their
// own tool sets to the same underlying model id without interfering.
func (m *BifrostChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if len(tools) == 0 {
		return m, nil
	}
	return &BifrostChatModel{
		gateway:      m.gateway,
		modelID:      m.modelID,
		tools:        tools,
		temperature:  m.temperature,
		setTemp:      m.setTemp,
		reasoning:    m.reasoning,
		setReasoning: m.setReasoning,
		toolChoice:   m.toolChoice,
		pool:         m.pool,
	}, nil
}

// WithToolChoice returns a copy that overrides the model's tool_choice
// field. The router ADK uses this with "required" to force delegation.
// Passing "" clears the override and falls back to the default "auto".
func (m *BifrostChatModel) WithToolChoice(c string) *BifrostChatModel {
	if m == nil {
		return nil
	}
	out := *m
	out.toolChoice = c
	return &out
}

// Generate implements model.BaseChatModel — non-streaming call to Bifrost.
// The body is fully consumed and closed inside parseChatCompletion.
func (m *BifrostChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if m == nil {
		return nil, ErrNoChatModel
	}
	if m.pool != nil {
		return m.pool.Generate(ctx, m, input, opts...)
	}
	req := m.toChatRequest(input, false)

	body, err := m.gateway.ChatCompletions(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("bifrost generate: %w", err)
	}
	defer body.Close()

	msg, prompt, completion, err := parseChatCompletion(body)
	if err != nil {
		return nil, err
	}
	RecordUsage(ctx, prompt, completion)
	return msg, nil
}
