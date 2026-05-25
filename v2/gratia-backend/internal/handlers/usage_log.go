package handlers

import (
	"context"
	"encoding/json"
	"time"

	"gratia/internal/db"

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
	q := db.New(db.Pool)
	_, _ = q.InsertUsageLog(ctx, db.InsertUsageLogParams{
		UserID:     userID,
		LLMID:      uuid.NullUUID{UUID: llm.ID, Valid: true},
		ProviderID: uuid.NullUUID{},
		Model:      llm.Name,
		Operation:  "chat",
		TokensIn:   tokensIn,
		TokensOut:  tokensOut,
		LatencyMs:  pgtype.Int4{Int32: int32(latencyMs), Valid: latencyMs > 0},
		Metadata:   meta,
		StatusCode: pgtype.Int4{Int32: int32(statusCode), Valid: true},
		Source:     source,
	})
}

func parseChatUsage(body []byte) (tokensIn, tokensOut int32) {
	var resp struct {
		Usage struct {
			PromptTokens     int32 `json:"prompt_tokens"`
			CompletionTokens int32 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, 0
	}
	return resp.Usage.PromptTokens, resp.Usage.CompletionTokens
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
