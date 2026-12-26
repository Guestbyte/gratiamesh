package evalrunner

import (
	"context"
	"encoding/json"

	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func recordEvalUsage(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	agent db.GratiaAgent,
	acc *llmgateway.UsageAccumulator,
	latencyMs int,
) {
	if acc == nil || !run.CreatedBy.Valid {
		return
	}
	meta, _ := json.Marshal(map[string]any{
		"eval_run_id": run.ID.String(),
		"suite_id":    run.SuiteID.String(),
	})
	model := agent.Name
	llmID := uuid.NullUUID{}
	if agent.LLMID.Valid {
		llmID = agent.LLMID
		if llm, err := q.GetLLMByID(ctx, agent.LLMID.UUID); err == nil {
			model = llmgateway.ModelLabel(llm.Provider, llm.ModelName, llm.Name)
		}
	}
	_ = llmgateway.RecordUsageLog(ctx, q, db.InsertUsageLogParams{
		UserID:     run.CreatedBy.UUID,
		LLMID:      llmID,
		ProviderID: uuid.NullUUID{},
		Model:      model,
		Operation:  "chat",
		TokensIn:   acc.PromptTokens,
		TokensOut:  acc.CompletionTokens,
		LatencyMs:  pgtype.Int4{Int32: int32(latencyMs), Valid: latencyMs > 0},
		Metadata:   meta,
		StatusCode: pgtype.Int4{Int32: 200, Valid: true},
		Source:     "eval",
		AgentID:    uuid.NullUUID{UUID: agent.ID, Valid: true},
	})
}

func recordEvalUsageLLM(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	llm db.GratiaLLM,
	acc *llmgateway.UsageAccumulator,
	latencyMs int,
) {
	if acc == nil || !run.CreatedBy.Valid {
		return
	}
	meta, _ := json.Marshal(map[string]any{
		"eval_run_id": run.ID.String(),
		"suite_id":    run.SuiteID.String(),
		"target":      "llm",
	})
	model := llmgateway.ModelLabel(llm.Provider, llm.ModelName, llm.Name)
	_ = llmgateway.RecordUsageLog(ctx, q, db.InsertUsageLogParams{
		UserID:     run.CreatedBy.UUID,
		LLMID:      uuid.NullUUID{UUID: llm.ID, Valid: true},
		ProviderID: uuid.NullUUID{},
		Model:      model,
		Operation:  "chat",
		TokensIn:   acc.PromptTokens,
		TokensOut:  acc.CompletionTokens,
		LatencyMs:  pgtype.Int4{Int32: int32(latencyMs), Valid: latencyMs > 0},
		Metadata:   meta,
		StatusCode: pgtype.Int4{Int32: 200, Valid: true},
		Source:     "eval",
		AgentID:    uuid.NullUUID{},
	})
}
