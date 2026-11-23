package llmgateway_test

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/require"
)

type captureGateway struct {
	lastReq llmgateway.ChatRequest
}

func (g *captureGateway) ListModels(context.Context) ([]llmgateway.Model, error)        { return nil, nil }
func (g *captureGateway) EnsureProvider(context.Context, llmgateway.ProviderSpec) error { return nil }
func (g *captureGateway) DeleteProvider(context.Context, string) error                  { return nil }
func (g *captureGateway) ChatCompletions(_ context.Context, req llmgateway.ChatRequest) (io.ReadCloser, error) {
	g.lastReq = req
	return io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)), nil
}
func (g *captureGateway) Usage(context.Context, time.Time) (llmgateway.UsageReport, error) {
	return llmgateway.UsageReport{}, nil
}

func TestBifrostChatModelToolsUseOpenAIFieldNames(t *testing.T) {
	gw := &captureGateway{}
	m := llmgateway.NewBifrostChatModel(gw, "gpt-4")
	tools := []*schema.ToolInfo{{
		Name: "call_agent_toyota",
		Desc: "Toyota specialist",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"query": {Type: schema.String, Desc: "question", Required: true},
		}),
	}}
	m2, err := m.WithTools(tools)
	require.NoError(t, err)

	_, err = m2.Generate(context.Background(), []*schema.Message{{Role: schema.User, Content: "hi"}})
	require.NoError(t, err)

	raw, err := json.Marshal(gw.lastReq)
	require.NoError(t, err)
	body := string(raw)
	require.Contains(t, body, `"name":"call_agent_toyota"`)
	require.Contains(t, body, `"description":"Toyota specialist"`)
	require.Contains(t, body, `"parameters"`)
	require.Contains(t, body, `"tools"`)
	require.NotContains(t, body, `"Name"`)
	require.NotContains(t, body, `"config":{"tools"`)
}

func TestBifrostChatModelWithToolChoice_Override(t *testing.T) {
	gw := &captureGateway{}
	m := llmgateway.NewBifrostChatModel(gw, "gpt-4")

	// empty string keeps the default "auto" applied inside toChatRequest
	empty := m.WithToolChoice("")
	require.NotNil(t, empty)
	require.Equal(t, empty, m)

	// explicit override returns a NEW instance carrying the override
	required := m.WithToolChoice("required")
	require.NotNil(t, required)
	require.NotEqual(t, m, required)

	// nil receiver is safe (callers may chain without guard)
	var nilM *llmgateway.BifrostChatModel
	require.Nil(t, nilM.WithToolChoice("required"))
}

func TestBifrostChatModelToolMessage_PropagatesToolCallIDAndName(t *testing.T) {
	gw := &captureGateway{}
	m := llmgateway.NewBifrostChatModel(gw, "gpt-4")

	_, err := m.Generate(context.Background(), []*schema.Message{
		{Role: schema.User, Content: "ping"},
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{
			{ID: "call_abc", Function: schema.FunctionCall{Name: "do_thing"}},
		}},
		{Role: schema.Tool, Content: "tool result", ToolCallID: "call_abc", Name: "do_thing"},
	})
	require.NoError(t, err)

	require.Len(t, gw.lastReq.Messages, 3)
	toolMsg := gw.lastReq.Messages[2]
	require.Equal(t, "tool", toolMsg.Role)
	require.Equal(t, "call_abc", toolMsg.ToolCallID, "tool_call_id must be forwarded so upstream can match")
	require.Equal(t, "do_thing", toolMsg.Name, "name must be forwarded alongside tool_call_id")
}

func TestBifrostChatModelWithReasoningConfig(t *testing.T) {
	gw := &captureGateway{}
	maxTokens := 128
	model := llmgateway.NewBifrostChatModel(gw, "gpt-4").WithReasoningConfig(llmgateway.ChatReasoning{
		Effort:    "low",
		MaxTokens: &maxTokens,
	})
	_, err := model.Generate(context.Background(), []*schema.Message{{Role: schema.User, Content: "hi"}})
	require.NoError(t, err)
	require.NotNil(t, gw.lastReq.Reasoning)
	require.Equal(t, "low", gw.lastReq.Reasoning.Effort)
	require.NotNil(t, gw.lastReq.Reasoning.MaxTokens)
	require.Equal(t, maxTokens, *gw.lastReq.Reasoning.MaxTokens)
}

func TestBifrostChatModelWithEmptyReasoningConfig(t *testing.T) {
	gw := &captureGateway{}
	model := llmgateway.NewBifrostChatModel(gw, "gpt-4").WithReasoningConfig(llmgateway.ChatReasoning{})
	_, err := model.Generate(context.Background(), []*schema.Message{{Role: schema.User, Content: "hi"}})
	require.NoError(t, err)
	require.NotNil(t, gw.lastReq.Reasoning, "an explicit empty reasoning object must be forwarded")
	require.Empty(t, gw.lastReq.Reasoning.Effort)
	require.Nil(t, gw.lastReq.Reasoning.MaxTokens)
}

func TestBifrostChatModelWithReasoning(t *testing.T) {
	gw := &captureGateway{}
	m := llmgateway.NewBifrostChatModel(gw, "gpt-4").WithReasoning("high")
	require.NotNil(t, m)
	_, err := m.Generate(context.Background(), []*schema.Message{{Role: schema.User, Content: "hi"}})
	require.NoError(t, err)
	require.NotNil(t, gw.lastReq.Reasoning)
	require.Equal(t, "high", gw.lastReq.Reasoning.Effort)

	m2, err := m.WithTools([]*schema.ToolInfo{{Name: "t", Desc: "d"}})
	require.NoError(t, err)
	_, err = m2.Generate(context.Background(), []*schema.Message{{Role: schema.User, Content: "hi"}})
	require.NoError(t, err)
	require.NotNil(t, gw.lastReq.Reasoning)
	require.Equal(t, "high", gw.lastReq.Reasoning.Effort)
}
