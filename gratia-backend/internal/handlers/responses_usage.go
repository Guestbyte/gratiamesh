package handlers

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

func logResponsesUsage(ctx context.Context, userID uuid.UUID, llm db.GratiaLLM, modelRequested string, statusCode int, tokensIn, tokensOut int32, latencyMs int, stream bool, extra activityMetadata) {
	logChatCompletionUsage(ctx, userID, llm, modelRequested, statusCode, tokensIn, tokensOut, latencyMs, stream, "responses", extra)
}

func logResponsesAgentUsage(ctx context.Context, userID uuid.UUID, agent db.GratiaAgent, modelRequested string, statusCode int, tokensIn, tokensOut int32, latencyMs int, stream bool, extra activityMetadata) {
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
		"stream":          stream,
		"model_requested": modelRequested,
		"api":             "responses",
		"agent_id":        agent.ID.String(),
		"agent_indicator": agent.Indicator,
		"agent_name":      agent.Name,
	}
	meta := buildActivityMetadata(base, extra)
	var llmID uuid.NullUUID
	model := agent.Name
	if agent.LLMID.Valid {
		llmID = agent.LLMID
	}
	insertUsageLogWithAgent(ctx, userID, llmID, uuid.NullUUID{UUID: agent.ID, Valid: true}, model, "chat", tokensIn, tokensOut, latencyMs, statusCode, "responses_agent", meta)
}
