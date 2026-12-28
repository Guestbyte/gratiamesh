package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
)

// routeLLMClient implements textgraphsvc.LLMClient via ResolveLLMUpstreamRoute.
// When the provider is upstream=direct (e.g. OpenRouter), calls go direct —
// not through Bifrost.
type routeLLMClient struct {
	gw      llmgateway.Gateway
	modelID string
	direct  bool
}

// LLMClientForUUID builds a chat client + model id for DI probe / extract / propose.
// Returns (nil, "", err) when the LLM is missing or the route cannot be resolved.
func LLMClientForUUID(ctx context.Context, q *db.Queries, llmID uuid.UUID) (textgraphsvc.LLMClient, string, error) {
	if q == nil || llmID == uuid.Nil {
		return nil, "", fmt.Errorf("llm id required")
	}
	llm, err := q.GetLLMByID(ctx, llmID)
	if err != nil {
		return nil, "", fmt.Errorf("load llm: %w", err)
	}
	if !llm.Enabled {
		return nil, "", fmt.Errorf("llm is disabled")
	}
	if llmgateway.IsPoolLLM(llm) {
		return &poolRouteLLMClient{q: q, poolLLM: llm}, llm.Name, nil
	}
	route, err := llmgateway.ResolveLLMUpstreamRoute(ctx, q, llm)
	if err != nil {
		return nil, "", err
	}
	if !route.Direct {
		raw := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase())
		bc, ok := raw.(*llmgateway.BifrostClient)
		if !ok {
			return nil, "", fmt.Errorf("bifrost client unavailable")
		}
		if serr := bc.SyncLLM(ctx, q, llm); serr != nil {
			return nil, "", fmt.Errorf("bifrost sync: %w", serr)
		}
		route.Gateway = bc
		route.ModelID = llmgateway.BifrostModelID(llm.Provider, llmgateway.EffectiveModelName(llm.ModelName, llm.Name))
	}
	if route.Gateway == nil || route.ModelID == "" {
		return nil, "", fmt.Errorf("empty LLM upstream route")
	}
	return &routeLLMClient{gw: route.Gateway, modelID: route.ModelID, direct: route.Direct}, route.ModelID, nil
}

// LLMClientForKnowledgeDI picks the knowledge DI LLM (or settings / first chat).
func LLMClientForKnowledgeDI(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (client textgraphsvc.LLMClient, model string, err error) {
	defer func() { setPoolClientOwner(client, k.OwnerUserID) }()
	if q == nil {
		return nil, "", fmt.Errorf("nil queries")
	}
	if k.DiLLMID.Valid {
		return LLMClientForUUID(ctx, q, k.DiLLMID.UUID)
	}
	if s, err := q.GetAppSettings(ctx); err == nil && s.EntityExtractionLLMID.Valid {
		return LLMClientForUUID(ctx, q, s.EntityExtractionLLMID.UUID)
	}
	llms, err := q.ListLLMs(ctx)
	if err != nil {
		return nil, "", err
	}
	for _, llm := range llms {
		if !llm.Enabled {
			continue
		}
		mn := strings.ToLower(llm.ModelName + " " + llm.Name)
		if strings.Contains(mn, "embed") {
			continue
		}
		extra := strings.ToLower(string(llm.Extra))
		if strings.Contains(extra, `"type":"embeddings"`) || strings.Contains(extra, `"type": "embeddings"`) {
			continue
		}
		return LLMClientForUUID(ctx, q, llm.ID)
	}
	return nil, "", fmt.Errorf("no enabled chat LLM for DI")
}

func setPoolClientOwner(client textgraphsvc.LLMClient, owner uuid.NullUUID) {
	if c, ok := client.(*poolRouteLLMClient); ok {
		c.owner = owner
	}
}

// IsDirect reports whether this client talks to the provider without Bifrost.
func (c *routeLLMClient) IsDirect() bool {
	return c != nil && c.direct
}

// ModelID returns the upstream model field used for chat.
func (c *routeLLMClient) ModelID() string {
	if c == nil {
		return ""
	}
	return c.modelID
}

func (c *routeLLMClient) Complete(ctx context.Context, req textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error) {
	if c == nil || c.gw == nil {
		return textgraphsvc.CompletionResponse{}, fmt.Errorf("nil route LLM client")
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = c.modelID
	}
	temp := req.Temperature
	chat := llmgateway.ChatRequest{
		Model:       model,
		Temperature: &temp,
	}
	if s := strings.TrimSpace(req.SystemPrompt); s != "" {
		chat.Messages = append(chat.Messages, llmgateway.ChatMessage{Role: "system", Content: s})
	}
	chat.Messages = append(chat.Messages, llmgateway.ChatMessage{Role: "user", Content: req.UserPrompt})
	if req.JSONMode {
		chat.ResponseFormat = map[string]string{"type": "json_object"}
	}
	body, err := c.gw.ChatCompletions(ctx, chat)
	if err != nil {
		return textgraphsvc.CompletionResponse{}, err
	}
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, 512*1024))
	if err != nil {
		return textgraphsvc.CompletionResponse{}, fmt.Errorf("read chat response: %w", err)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return textgraphsvc.CompletionResponse{}, fmt.Errorf("decode chat response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return textgraphsvc.CompletionResponse{}, fmt.Errorf("empty choices")
	}
	out := textgraphsvc.CompletionResponse{Content: parsed.Choices[0].Message.Content}
	if parsed.Usage != nil {
		out.TokensIn = parsed.Usage.PromptTokens
		out.TokensOut = parsed.Usage.CompletionTokens
	}
	return out, nil
}

type poolRouteLLMClient struct {
	q       *db.Queries
	poolLLM db.GratiaLLM
	owner   uuid.NullUUID
}

func (c *poolRouteLLMClient) Complete(ctx context.Context, req textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error) {
	temp := req.Temperature
	chat := llmgateway.ChatRequest{Model: c.poolLLM.Name, Temperature: &temp}
	if s := strings.TrimSpace(req.SystemPrompt); s != "" {
		chat.Messages = append(chat.Messages, llmgateway.ChatMessage{Role: "system", Content: s})
	}
	chat.Messages = append(chat.Messages, llmgateway.ChatMessage{Role: "user", Content: req.UserPrompt})
	if req.JSONMode {
		chat.ResponseFormat = map[string]string{"type": "json_object"}
	}
	raw, cand, trace, err := llmgateway.ExecutePoolChatRequest(ctx, c.q, c.poolLLM, chat, llmgateway.PoolRequestRequirements{
		EstimatedInputTokens: (len(req.SystemPrompt) + len(req.UserPrompt)) / 4,
	})
	if err != nil {
		return textgraphsvc.CompletionResponse{}, err
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return textgraphsvc.CompletionResponse{}, fmt.Errorf("decode chat response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return textgraphsvc.CompletionResponse{}, fmt.Errorf("empty choices")
	}
	out := textgraphsvc.CompletionResponse{Content: parsed.Choices[0].Message.Content}
	if parsed.Usage != nil {
		out.TokensIn = parsed.Usage.PromptTokens
		out.TokensOut = parsed.Usage.CompletionTokens
	}
	if cand.LLM.ID != uuid.Nil {
		_ = llmgateway.RecordIngestionPoolUsage(ctx, c.q, c.owner, db.InsertUsageLogParams{
			LLMID:     uuid.NullUUID{UUID: cand.LLM.ID, Valid: true},
			Model:     c.poolLLM.Name,
			TokensIn:  int32(out.TokensIn),
			TokensOut: int32(out.TokensOut),
			Metadata:  llmgateway.MergePoolTraceIntoMetadata([]byte(`{"source":"knowledge_di"}`), &trace),
		})
	}
	return out, nil
}
