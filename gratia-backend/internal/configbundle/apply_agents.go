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
	dpByName := map[string]uuid.UUID{}
	if dps, err := q.ListAllDataProducts(ctx); err == nil {
		for _, dp := range dps {
			dpByName[dp.Name] = dp.ID
		}
	}
	glossByTerm := map[string]uuid.UUID{}
	if gls, err := q.ListGlossaryFiltered(ctx, db.ListGlossaryFilteredParams{}); err == nil {
		for _, g := range gls {
			glossByTerm[g.Term] = g.ID
		}
	}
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
		var streamResp, showSteps pgtype.Bool
		if d.StreamResponses != nil {
			streamResp = pgtype.Bool{Bool: *d.StreamResponses, Valid: true}
		}
		if d.ShowExecutionSteps != nil {
			showSteps = pgtype.Bool{Bool: *d.ShowExecutionSteps, Valid: true}
		}
		params := db.CreateAgentParams{
			Indicator: d.Indicator, Name: d.Name, AgentType: d.AgentType, LLMID: llmID,
			Description: textOrNull(d.Description), SystemPrompt: textOrNull(d.SystemPrompt),
			Enabled: d.Enabled, KnowledgeIds: kids, ChatMemoryLimit: mem,
			OrchestrationConfig: mapJSON(d.OrchestrationConfig), TokenQuota: mapJSON(d.TokenQuota),
			RunBudget: mapJSON(d.RunBudget), RequireRagCitation: d.RequireRagCitation,
			ReasoningEffort: textOrNull(d.ReasoningEffort), ContextPolicy: mapJSON(d.ContextPolicy),
			StreamResponses: streamResp, ShowExecutionSteps: showSteps,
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
			agent, err = q.UpdateAgent(ctx, db.UpdateAgentParams{
				ID: existing.ID, Name: params.Name, AgentType: params.AgentType, LLMID: params.LLMID,
				Description: params.Description, SystemPrompt: params.SystemPrompt, Temperature: params.Temperature,
				Enabled: params.Enabled, AvatarURL: existing.AvatarURL, KnowledgeIds: params.KnowledgeIds,
				ChatMemoryLimit: params.ChatMemoryLimit, OrchestrationConfig: params.OrchestrationConfig,
				TokenQuota: params.TokenQuota, RunBudget: params.RunBudget,
				RequireRagCitation: pgtype.Bool{Bool: params.RequireRagCitation, Valid: true},
				ReasoningEffort:    params.ReasoningEffort,
				ContextPolicy:      params.ContextPolicy,
				StreamResponses:    streamResp,
				ShowExecutionSteps: showSteps,
			})
			if err != nil {
				return fmt.Errorf("update agent %s: %w", d.Indicator, err)
			}
		}
		if d.CostCenter != "" {
			if _, err := q.SetAgentCostCenter(ctx, db.SetAgentCostCenterParams{ID: agent.ID, CostCenter: d.CostCenter}); err != nil {
				return fmt.Errorf("agent cost_center %s: %w", d.Indicator, err)
			}
		}
		if d.PiiPolicy != "" || d.ToolHitl != nil || d.ToolPolicy != nil {
			pii := d.PiiPolicy
			if pii == "" {
				pii = agent.PiiPolicy
				if pii == "" {
					pii = "warn"
				}
			}
			hitl := agent.ToolHitl
			if d.ToolHitl != nil {
				hitl = mapJSON(d.ToolHitl)
			}
			if len(hitl) == 0 {
				hitl = []byte("{}")
			}
			tpol := agent.ToolPolicy
			if d.ToolPolicy != nil {
				tpol = mapJSON(d.ToolPolicy)
			}
			if len(tpol) == 0 {
				tpol = []byte("{}")
			}
			if err := q.UpdateAgentGovernance(ctx, db.UpdateAgentGovernanceParams{
				ID: agent.ID, ToolHitl: hitl, PiiPolicy: pii, ToolPolicy: tpol,
			}); err != nil {
				return fmt.Errorf("agent governance %s: %w", d.Indicator, err)
			}
		}
		if d.SandboxConfig != nil {
			// Imported sandbox configs are always disabled until an admin reviews and enables them.
			imported := make(map[string]interface{}, len(d.SandboxConfig))
			for k, v := range d.SandboxConfig {
				imported[k] = v
			}
			imported["enabled"] = false
			if _, err := q.SetAgentSandboxConfig(ctx, db.SetAgentSandboxConfigParams{
				ID: agent.ID, SandboxConfig: mapJSON(imported),
			}); err != nil {
				return fmt.Errorf("agent sandbox_config %s: %w", d.Indicator, err)
			}
		}
		if d.OutputSchema != nil {
			if _, err := q.UpdateAgentOutputSchema(ctx, db.UpdateAgentOutputSchemaParams{
				ID: agent.ID, OutputSchema: mapJSON(d.OutputSchema),
			}); err != nil {
				return fmt.Errorf("agent output_schema %s: %w", d.Indicator, err)
			}
		}
		if d.RequireLiteralQuotes {
			if _, err := q.UpdateAgentRequireLiteralQuotes(ctx, db.UpdateAgentRequireLiteralQuotesParams{
				ID: agent.ID, RequireLiteralQuotes: true,
			}); err != nil {
				return fmt.Errorf("agent require_literal_quotes %s: %w", d.Indicator, err)
			}
		}
		if len(d.DataProducts) > 0 || len(d.Glossary) > 0 {
			var dpIDs, glIDs []uuid.UUID
			for _, name := range d.DataProducts {
				if id, ok := dpByName[name]; ok {
					dpIDs = append(dpIDs, id)
				}
			}
			for _, term := range d.Glossary {
				if id, ok := glossByTerm[term]; ok {
					glIDs = append(glIDs, id)
				}
			}
			if _, err := q.UpdateAgentCatalogBindings(ctx, db.UpdateAgentCatalogBindingsParams{
				ID: agent.ID, DataProductIds: dpIDs, GlossaryIds: glIDs,
			}); err != nil {
				return fmt.Errorf("agent catalog bindings %s: %w", d.Indicator, err)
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
