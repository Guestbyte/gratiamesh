package llmgateway

import (
	"context"
	"fmt"
	"io"

	"gratia/internal/db"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// PoolExecutor backs a BifrostChatModel when the linked LLM is a Model Pool.
type PoolExecutor struct {
	queries *db.Queries
	poolLLM db.GratiaLLM
}

func NewPoolExecutor(q *db.Queries, poolLLM db.GratiaLLM) *PoolExecutor {
	return &PoolExecutor{queries: q, poolLLM: poolLLM}
}

func (p *PoolExecutor) requirementsFromInput(m *BifrostChatModel, input []*schema.Message) PoolRequestRequirements {
	var caps []string
	if len(m.tools) > 0 {
		caps = append(caps, "tools")
	}
	if m.setReasoning && m.reasoning.Effort != "" && m.reasoning.Effort != ReasoningEffortNone {
		caps = append(caps, "reasoning")
	}
	estChars := 0
	hasImage := false
	for _, msg := range input {
		if msg == nil {
			continue
		}
		estChars += len(msg.Content)
		for _, part := range msg.MultiContent {
			if part.Type == schema.ChatMessagePartTypeImageURL {
				hasImage = true
			}
			estChars += len(part.Text)
		}
	}
	if hasImage {
		caps = append(caps, "vision")
	}
	return PoolRequestRequirements{
		RequireCapabilities:  caps,
		EstimatedInputTokens: estChars / 4,
		SelectorQuery:        ExtractLastUserMessageFromSchema(input),
	}
}

func (p *PoolExecutor) memberChatModel(ctx context.Context, base *BifrostChatModel, cand PoolCandidate) (*BifrostChatModel, error) {
	route, err := ResolveLLMUpstreamRoute(ctx, p.queries, cand.LLM)
	if err != nil {
		return nil, err
	}
	if route.ModelID == "" {
		return nil, fmt.Errorf("llm %q: empty model id", cand.LLM.Name)
	}
	cm := NewBifrostChatModel(route.Gateway, route.ModelID)
	cm.tools = base.tools
	cm.temperature = base.temperature
	cm.setTemp = base.setTemp
	cm.toolChoice = base.toolChoice
	// Member reasoning_effort override takes precedence when configured on the pool member;
	// otherwise keep caller/agent reasoning or fall back to member LLM default.
	if cand.Member.ReasoningEffort != "" {
		cm = cm.WithReasoning(cand.Member.ReasoningEffort)
	} else if base.setReasoning {
		cm = cm.WithReasoningConfig(base.reasoning)
	} else if cand.LLM.ReasoningEffort.Valid && cand.LLM.ReasoningEffort.String != "" {
		cm = cm.WithReasoning(cand.LLM.ReasoningEffort.String)
	}
	return cm, nil
}

func (p *PoolExecutor) Generate(ctx context.Context, base *BifrostChatModel, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	req := p.requirementsFromInput(base, input)
	msg, _, _, err := ExecutePool(ctx, p.queries, p.poolLLM, req, func(attemptCtx context.Context, cand PoolCandidate) (*schema.Message, error) {
		cm, err := p.memberChatModel(attemptCtx, base, cand)
		if err != nil {
			return nil, err
		}
		return cm.Generate(attemptCtx, input, opts...)
	})
	return msg, err
}

// Stream tries pool members with fallback ONLY before the first SSE response
// body is returned. Once streaming begins, no mid-stream failover occurs.
func (p *PoolExecutor) Stream(ctx context.Context, base *BifrostChatModel, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	req := p.requirementsFromInput(base, input)
	sr, _, _, err := ExecutePool(ctx, p.queries, p.poolLLM, req, func(attemptCtx context.Context, cand PoolCandidate) (*schema.StreamReader[*schema.Message], error) {
		cm, err := p.memberChatModel(attemptCtx, base, cand)
		if err != nil {
			return nil, err
		}
		return cm.Stream(attemptCtx, input, opts...)
	})
	return sr, err
}

// ExecutePoolChatRequest runs a raw ChatRequest through a Model Pool (used by
// OCR vision extraction, Knowledge DI / ingestion jobs, and non-eino callers).
func ExecutePoolChatRequest(
	ctx context.Context,
	q *db.Queries,
	poolLLM db.GratiaLLM,
	chatReq ChatRequest,
	req PoolRequestRequirements,
) ([]byte, PoolCandidate, PoolRouteTrace, error) {
	if req.SelectorQuery == "" {
		req.SelectorQuery = ExtractLastUserMessageFromChatMessages(chatReq.Messages)
	}
	return ExecutePool(ctx, q, poolLLM, req, func(attemptCtx context.Context, cand PoolCandidate) ([]byte, error) {
		route, err := ResolveLLMUpstreamRoute(attemptCtx, q, cand.LLM)
		if err != nil {
			return nil, err
		}
		r := chatReq
		r.Model = route.ModelID
		if cand.Member.ReasoningEffort != "" {
			r.Reasoning = &ChatReasoning{Effort: cand.Member.ReasoningEffort}
		} else if r.Reasoning == nil && cand.LLM.ReasoningEffort.Valid && cand.LLM.ReasoningEffort.String != "" {
			r.Reasoning = &ChatReasoning{Effort: cand.LLM.ReasoningEffort.String}
		}
		body, err := route.Gateway.ChatCompletions(attemptCtx, r)
		if err != nil {
			return nil, err
		}
		defer body.Close()
		return io.ReadAll(io.LimitReader(body, maxChatCompletionBodyBytes))
	})
}

// ParseUsageFromBody extracts prompt and completion token counts from an OpenAI response body.
func ParseUsageFromBody(body []byte) (int32, int32) {
	return parseUsageJSON(body)
}
