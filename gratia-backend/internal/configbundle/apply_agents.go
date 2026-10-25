package configbundle

import (
	"context"
	"fmt"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func applyAgents(ctx context.Context, q *db.Queries, defs []AgentDef) error {
	for _, d := range defs {
		var llmID uuid.NullUUID
		if d.LLMName != "" {
			if llm, err := q.GetLLMByName(ctx, d.LLMName); err == nil {
				llmID = uuid.NullUUID{UUID: llm.ID, Valid: true}
			}
		}
		var kids []uuid.UUID
		for _, kn := range d.Knowledge {
			if row, n, err := firstKnowledgeByName(ctx, q, kn); err == nil && n > 0 {
				kids = append(kids, row.ID)
			}
		}
		if kids == nil {
			kids = []uuid.UUID{}
		}
		mem := d.ChatMemoryLimit
		if mem == 0 {
			mem = 20
		}
		params := db.CreateAgentParams{
			Indicator: d.Indicator, Name: d.Name, AgentType: d.AgentType, LLMID: llmID,
			Description: textOrNull(d.Description), SystemPrompt: textOrNull(d.SystemPrompt),
			Enabled: d.Enabled, KnowledgeIds: kids, ChatMemoryLimit: mem,
			OrchestrationConfig: mapJSON(d.OrchestrationConfig), TokenQuota: mapJSON(d.TokenQuota),
			RunBudget: mapJSON(d.RunBudget), RequireRagCitation: d.RequireRagCitation,
			ReasoningEffort: textOrNull(d.ReasoningEffort), ContextPolicy: mapJSON(d.ContextPolicy),
		}
		if d.Temperature != nil {
			params.Temperature = pgtype.Float8{Float64: *d.Temperature, Valid: true}
		}
		existing, err := q.GetAgentByIndicator(ctx, d.Indicator)
		var agent db.GratiaAgent
		if err == pgx.ErrNoRows {
			agent, err = q.CreateAgent(ctx, params)
			if err != nil {
				return fmt.Errorf("create agent %s: %w", d.Indicator, err)
			}
		} else if err != nil {
			return err
		} else {
			agent = existing
			_, err = q.UpdateAgent(ctx, db.UpdateAgentParams{
				ID: existing.ID, Name: params.Name, AgentType: params.AgentType, LLMID: params.LLMID,
				Description: params.Description, SystemPrompt: params.SystemPrompt, Temperature: params.Temperature,
				Enabled: params.Enabled, AvatarURL: existing.AvatarURL, KnowledgeIds: params.KnowledgeIds,
				ChatMemoryLimit: params.ChatMemoryLimit, OrchestrationConfig: params.OrchestrationConfig,
				TokenQuota: params.TokenQuota, RunBudget: params.RunBudget,
				RequireRagCitation: pgtype.Bool{Bool: params.RequireRagCitation, Valid: true},
				ReasoningEffort:    params.ReasoningEffort,
				ContextPolicy:      params.ContextPolicy,
			})
			if err != nil {
				return fmt.Errorf("update agent %s: %w", d.Indicator, err)
			}
		}
		_ = q.ClearAgentTools(ctx, agent.ID)
		for _, tn := range d.Tools {
			if t, err := q.GetToolByName(ctx, tn); err == nil {
				_ = q.AddAgentTool(ctx, db.AddAgentToolParams{AgentID: agent.ID, ToolID: t.ID})
			}
		}
		_ = q.ClearAgentToolGroups(ctx, agent.ID)
		for _, gs := range d.ToolGroups {
			if g, err := q.GetToolGroupBySlug(ctx, gs); err == nil {
				_ = q.AddAgentToolGroup(ctx, db.AddAgentToolGroupParams{AgentID: agent.ID, GroupID: g.ID})
			}
		}
	}
	return nil
}
