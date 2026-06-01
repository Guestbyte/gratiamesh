package handlers

import (
	"context"
	"encoding/json"
	"time"

	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func logChatCompletionUsage(ctx context.Context, userID uuid.UUID, llm db.GratiaLLM, modelRequested string, statusCode int, tokensIn, tokensOut int32, latencyMs int, stream bool, source string) {
	if source == "" {
		source = "raw"
	}
	if db.Pool == nil {
		return
	}
	meta, _ := json.Marshal(map[string]interface{}{
		"stream":          stream,
		"model_requested": modelRequested,
	})
	insertUsageLog(ctx, userID, uuid.NullUUID{UUID: llm.ID, Valid: true}, llm.Name, "chat", tokensIn, tokensOut, latencyMs, statusCode, source, meta)
}

func logAgentRunUsage(ctx context.Context, userID uuid.UUID, llm *db.GratiaLLM, agent db.GratiaAgent, statusCode, latencyMs int, calledAgent, calledAgentName string, tokensIn, tokensOut int32) {
	if db.Pool == nil || userID == uuid.Nil {
		return
	}
	meta, _ := json.Marshal(map[string]interface{}{
		"agent_id":          agent.ID.String(),
		"agent_indicator":   agent.Indicator,
		"agent_name":        agent.Name,
		"agent_type":        agent.AgentType,
		"called_agent":      calledAgent,
		"called_agent_name": calledAgentName,
	})
	model := agent.Name
	var llmID uuid.NullUUID
	if llm != nil {
		model = llm.Name
		llmID = uuid.NullUUID{UUID: llm.ID, Valid: true}
	}
	insertUsageLog(ctx, userID, llmID, model, "chat", tokensIn, tokensOut, latencyMs, statusCode, "agent", meta)
}

func insertUsageLog(ctx context.Context, userID uuid.UUID, llmID uuid.NullUUID, model, operation string, tokensIn, tokensOut int32, latencyMs, statusCode int, source string, meta []byte) {
	q := db.New(db.Pool)
	_, _ = q.InsertUsageLog(ctx, db.InsertUsageLogParams{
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
