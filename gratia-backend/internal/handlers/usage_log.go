package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// channelMetaFromCtx attaches agent_channel id/kind when the request used ch_* or embed guest.
func channelMetaFromCtx(ctx context.Context) activityMetadata {
	chID, ok := auth.EmbedChannelID(ctx)
	if !ok {
		return activityMetadata{}
	}
	kind := auth.ChannelKind(ctx)
	if kind == "" {
		kind = "api"
	}
	return activityMetadata{ChannelID: chID.String(), ChannelKind: kind}
}

// activityMetadata holds the optional, truncated telemetry that lands in
// usage_log.metadata alongside the basic accounting fields. Each string is
// truncated to keep the JSONB row small (a few KB at most). Tool calls are
// encoded as a JSON array of {name,args_preview} so the dashboard can render
// them without re-parsing the original OpenAI body.
type activityMetadata struct {
	UserPromptPreview string            `json:"user_prompt_preview,omitempty"`
	ResponsePreview   string            `json:"response_preview,omitempty"`
	FinishReason      string            `json:"finish_reason,omitempty"`
	ResponseToolCalls []activityToolRef `json:"response_tool_calls,omitempty"`
	UserAgent         string            `json:"user_agent,omitempty"`
	ClientIP          string            `json:"client_ip,omitempty"`
	BifrostModel      string            `json:"bifrost_model,omitempty"`
	ErrorMessage      string            `json:"error_message,omitempty"`
	ChannelID         string            `json:"channel_id,omitempty"`
	ChannelKind       string            `json:"channel_kind,omitempty"`
}

type activityToolRef struct {
	Name string `json:"name"`
	Args string `json:"args,omitempty"`
}

func buildActivityMetadata(base map[string]interface{}, extra activityMetadata) []byte {
	for k, v := range base {
		if _, ok := extraOverrideKeys[k]; ok {
			continue
		}
		if s, ok := v.(string); ok {
			v = truncateForLog(s, 256)
		}
		base[k] = v
	}
	if extra.UserPromptPreview != "" {
		base["user_prompt_preview"] = truncateForLog(extra.UserPromptPreview, 600)
	}
	if extra.ResponsePreview != "" {
		base["response_preview"] = truncateForLog(extra.ResponsePreview, 600)
	}
	if extra.FinishReason != "" {
		base["finish_reason"] = extra.FinishReason
	}
	if len(extra.ResponseToolCalls) > 0 {
		base["response_tool_calls"] = extra.ResponseToolCalls
	}
	if extra.UserAgent != "" {
		base["user_agent"] = truncateForLog(extra.UserAgent, 200)
	}
	if extra.ClientIP != "" {
		base["client_ip"] = extra.ClientIP
	}
	if extra.BifrostModel != "" {
		base["bifrost_model"] = extra.BifrostModel
	}
	if extra.ErrorMessage != "" {
		base["error_message"] = truncateForLog(extra.ErrorMessage, 400)
	}
	if extra.ChannelID != "" {
		base["channel_id"] = extra.ChannelID
	}
	if extra.ChannelKind != "" {
		base["channel_kind"] = extra.ChannelKind
	}
	out, _ := json.Marshal(base)
	return out
}

var extraOverrideKeys = map[string]struct{}{
	"user_prompt_preview": {},
	"response_preview":    {},
	"finish_reason":       {},
	"response_tool_calls": {},
	"user_agent":          {},
	"client_ip":           {},
	"bifrost_model":       {},
	"error_message":       {},
}

func toolCallRefsFromBody(body []byte) []activityToolRef {
	if len(body) == 0 {
		return nil
	}
	var resp struct {
		Choices []struct {
			Message struct {
				ToolCalls []struct {
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || len(resp.Choices) == 0 {
		return nil
	}
	tcs := resp.Choices[0].Message.ToolCalls
	if len(tcs) == 0 {
		return nil
	}
	out := make([]activityToolRef, 0, len(tcs))
	for _, tc := range tcs {
		name := strings.TrimSpace(tc.Function.Name)
		if name == "" {
			continue
		}
		ref := activityToolRef{Name: name}
		if args := strings.TrimSpace(tc.Function.Arguments); args != "" {
			ref.Args = truncateForLog(args, 240)
		}
		out = append(out, ref)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

func logChatCompletionUsage(ctx context.Context, userID uuid.UUID, llm db.GratiaLLM, modelRequested string, statusCode int, tokensIn, tokensOut int32, latencyMs int, stream bool, source string, extra activityMetadata) {
	if source == "" {
		source = "raw"
	}
	if db.Pool == nil {
		return
	}
	base := map[string]interface{}{
		"stream":          stream,
		"model_requested": modelRequested,
	}
	meta := buildActivityMetadata(base, extra)
	insertUsageLog(ctx, userID, uuid.NullUUID{UUID: llm.ID, Valid: true}, llm.Name, "chat", tokensIn, tokensOut, latencyMs, statusCode, source, meta)
}

func logAgentRunUsage(ctx context.Context, userID uuid.UUID, llm *db.GratiaLLM, agent db.GratiaAgent, statusCode, latencyMs int, calledAgent, calledAgentName string, tokensIn, tokensOut int32, extra activityMetadata) {
	if db.Pool == nil || userID == uuid.Nil {
		return
	}
	if ch := channelMetaFromCtx(ctx); ch.ChannelID != "" {
		if extra.ChannelID == "" {
			extra.ChannelID = ch.ChannelID
		}
		if extra.ChannelKind == "" {
			extra.ChannelKind = ch.ChannelKind
		}
	}
	base := map[string]interface{}{
		"agent_id":          agent.ID.String(),
		"agent_indicator":   agent.Indicator,
		"agent_name":        agent.Name,
		"agent_type":        agent.AgentType,
		"called_agent":      calledAgent,
		"called_agent_name": calledAgentName,
	}
	meta := buildActivityMetadata(base, extra)
	model := agent.Name
	var llmID uuid.NullUUID
	if llm != nil {
		model = llm.Name
		llmID = uuid.NullUUID{UUID: llm.ID, Valid: true}
	}
	insertUsageLogWithAgent(ctx, userID, llmID, uuid.NullUUID{UUID: agent.ID, Valid: true}, model, "chat", tokensIn, tokensOut, latencyMs, statusCode, "agent", meta)
}

func insertUsageLog(ctx context.Context, userID uuid.UUID, llmID uuid.NullUUID, model, operation string, tokensIn, tokensOut int32, latencyMs, statusCode int, source string, meta []byte) {
	insertUsageLogWithAgent(ctx, userID, llmID, uuid.NullUUID{}, model, operation, tokensIn, tokensOut, latencyMs, statusCode, source, meta)
}

func insertUsageLogWithAgent(ctx context.Context, userID uuid.UUID, llmID, agentID uuid.NullUUID, model, operation string, tokensIn, tokensOut int32, latencyMs, statusCode int, source string, meta []byte) {
	q := db.New(db.Pool)
	_ = llmgateway.RecordUsageLog(ctx, q, db.InsertUsageLogParams{
		UserID:     userID,
		LLMID:      llmID,
		ProviderID: uuid.NullUUID{},
		Model:      model,
		Operation:  operation,
		TokensIn:   tokensIn,
		TokensOut:  tokensOut,
		LatencyMs:  pgtype.Int4{Int32: int32(latencyMs), Valid: latencyMs > 0},
		Metadata:   meta,
		StatusCode: pgtype.Int4{Int32: int32(statusCode), Valid: statusCode > 0},
		Source:     source,
		AgentID:    agentID,
	})
}

func parseChatUsage(body []byte) (tokensIn, tokensOut int32) {
	return llmgateway.ParseUsageFromChatBody(body)
}

func parseStreamFlag(rawBody []byte) bool {
	var req struct {
		Stream bool `json:"stream"`
	}
	_ = json.Unmarshal(rawBody, &req)
	return req.Stream
}

func parseRequestedModel(rawBody []byte) string {
	var req struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal(rawBody, &req)
	return req.Model
}

func timestamptzSince(d time.Duration) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Now().Add(-d), Valid: true}
}
