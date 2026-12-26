package llmgateway

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"strconv"

	"gratia/internal/costestimate"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// CaptureRun remembers the root agent run and its cost center at execution start.
func CaptureRun(ctx context.Context, runID uuid.UUID, agent db.GratiaAgent) {
	acc := UsageAccumulatorFromContext(ctx)
	if acc == nil || acc.captured {
		return
	}
	acc.captured = true
	acc.runID = runID
	acc.agentID = agent.ID
	acc.costCenter = agent.CostCenter
}

// RecordUsageLog is the shared writer for usage_log. Missing or invalid prices
// store a NULL cost and never prevent the usage row from being written.
func RecordUsageLog(ctx context.Context, q *db.Queries, p db.InsertUsageLogParams) error {
	info, err := q.GetUsagePricingContext(ctx, db.GetUsagePricingContextParams{AgentID: p.AgentID, LLMID: p.LLMID})
	costCenter := ""
	if err != nil {
		log.Printf("usage_log: pricing lookup failed: %v", err)
	} else {
		costCenter = info.CostCenter
		var prices map[string]costestimate.ModelPrice
		if len(info.ModelPrices) > 0 && json.Unmarshal(info.ModelPrices, &prices) == nil && len(prices) > 0 {
			model := EffectiveModelName(info.ModelName, info.LLMName)
			if model == "" && !p.LLMID.Valid && !p.AgentID.Valid {
				model = p.Model
			}
			if price, ok := costestimate.Lookup(prices, info.Provider, model); ok {
				usd := price.Cost(int64(p.TokensIn), int64(p.TokensOut))
				if !math.IsNaN(usd) && !math.IsInf(usd, 0) && usd >= 0 && usd < 1e10 {
					_ = p.CostEstimate.Scan(strconv.FormatFloat(usd, 'f', 10, 64))
				}
			}
		}
	}
	if acc := UsageAccumulatorFromContext(ctx); acc != nil && acc.captured && p.AgentID.Valid && acc.agentID == p.AgentID.UUID {
		if acc.runID != uuid.Nil {
			p.RunID = uuid.NullUUID{UUID: acc.runID, Valid: true}
		}
		costCenter = acc.costCenter
	}
	p.CostCenter = pgtype.Text{String: costCenter, Valid: costCenter != ""}
	_, err = q.InsertUsageLog(ctx, p)
	return err
}
