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

// MergePoolTraceIntoMetadata adds requested_model, route_id, resolved_model,
// reasoning_effort, route_reason, and attempts into usage_log.metadata JSON.
func MergePoolTraceIntoMetadata(existing []byte, trace *PoolRouteTrace) []byte {
	if trace == nil {
		return existing
	}
	meta := map[string]any{}
	if len(existing) > 0 {
		_ = json.Unmarshal(existing, &meta)
	}
	meta["requested_model"] = trace.RequestedModel
	meta["route_id"] = trace.RouteID.String()
	if trace.ResolvedModel != "" {
		meta["resolved_model"] = trace.ResolvedModel
	}
	if trace.ResolvedLLMID != uuid.Nil {
		meta["resolved_llm_id"] = trace.ResolvedLLMID.String()
	}
	if trace.ReasoningEffort != "" {
		meta["reasoning_effort"] = trace.ReasoningEffort
	}
	if trace.RouteReason != "" {
		meta["route_reason"] = trace.RouteReason
	}
	if trace.Strategy != "" {
		meta["route_strategy"] = trace.Strategy
	}
	if trace.Selector != nil {
		meta["route_selector"] = trace.Selector
	}
	if len(trace.Attempts) > 0 {
		meta["route_attempts"] = trace.Attempts
	}
	b, err := json.Marshal(meta)
	if err != nil {
		return existing
	}
	return b
}

// RecordUsageLog is the shared writer for usage_log. Missing or invalid prices
// store a NULL cost and never prevent the usage row from being written.
// When a Model Pool resolved the call, usage_log.llm_id is ALWAYS attributed
// to the real resolved model so FinOps cost_estimate stays exact.
func RecordUsageLog(ctx context.Context, q *db.Queries, p db.InsertUsageLogParams) error {
	if trace := LastPoolResolution(ctx); trace != nil {
		if trace.ResolvedLLMID != uuid.Nil && (!p.LLMID.Valid || p.LLMID.UUID == trace.RouteID) {
			p.LLMID = uuid.NullUUID{UUID: trace.ResolvedLLMID, Valid: true}
		}
		p.Metadata = MergePoolTraceIntoMetadata(p.Metadata, trace)
	}
	if acc := UsageAccumulatorFromContext(ctx); acc != nil {
		if prov, sent, resp := acc.LastUpstream(); prov != "" || sent != "" || resp != "" {
			meta := map[string]any{}
			if len(p.Metadata) > 0 {
				_ = json.Unmarshal(p.Metadata, &meta)
			}
			if prov != "" {
				meta["provider_name"] = prov
			}
			if sent != "" {
				meta["model_sent"] = sent
			}
			if resp != "" {
				meta["model_response"] = resp
			}
			if b, merr := json.Marshal(meta); merr == nil {
				p.Metadata = b
			}
		}
	}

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
