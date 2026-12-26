package agentrun

import (
	"context"
	"log"
	"time"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// recordStoredRunUsage logs one execution segment of an async or resumed run.
func recordStoredRunUsage(ctx context.Context, q *db.Queries, run db.GratiaAgentRun, agent db.GratiaAgent, acc *llmgateway.UsageAccumulator, started time.Time, runErr error) {
	if acc == nil || run.UserID == uuid.Nil || acc.PromptTokens+acc.CompletionTokens == 0 {
		return
	}
	model := agent.Name
	if agent.LLMID.Valid {
		if llm, err := q.GetLLMByID(context.WithoutCancel(ctx), agent.LLMID.UUID); err == nil {
			model = llm.Name
		}
	}
	status := int32(200)
	if runErr != nil {
		if _, parked := agents.AsToolParked(runErr); !parked {
			status = 500
		}
	}
	latency := int32(time.Since(started).Milliseconds())
	err := llmgateway.RecordUsageLog(context.WithoutCancel(ctx), q, db.InsertUsageLogParams{
		UserID:     run.UserID,
		LLMID:      agent.LLMID,
		Model:      model,
		Operation:  "chat",
		TokensIn:   acc.PromptTokens,
		TokensOut:  acc.CompletionTokens,
		LatencyMs:  pgtype.Int4{Int32: latency, Valid: latency > 0},
		Metadata:   []byte("{}"),
		StatusCode: pgtype.Int4{Int32: status, Valid: true},
		Source:     "agent",
		AgentID:    uuid.NullUUID{UUID: agent.ID, Valid: true},
	})
	if err != nil {
		log.Printf("usage_log: record run %s: %v", run.ID, err)
	}
}
