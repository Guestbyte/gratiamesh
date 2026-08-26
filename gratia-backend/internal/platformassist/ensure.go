// Package platformassist ensures the system admin copiloto exists on every deploy.
// Boot upserts platform (gm_*) tools + agent:gratia-assistant + platform tool groups.
package platformassist

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/toolgroups"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const Indicator = "gratia-assistant"

// Ensure upserts catalog platform tools, the gratia-assistant agent, and its
// tool-group bindings. Idempotent; safe on every API/worker boot after migrations.
// Prefer preferred_llm when creating or when the agent has no llm_id yet.
func Ensure(ctx context.Context, queries *db.Queries) error {
	if queries == nil {
		return fmt.Errorf("platformassist: nil queries")
	}
	cat, err := loadCatalog()
	if err != nil {
		return err
	}
	if err := ensureTools(ctx, queries, cat.Tools); err != nil {
		return err
	}
	agent, created, err := ensureAgent(ctx, queries, cat)
	if err != nil {
		return err
	}
	if err := ensureGroupBindings(ctx, queries, agent.ID, cat.ToolGroups); err != nil {
		return err
	}
	if created {
		log.Printf("[boot] platformassist: created agent %s", Indicator)
	} else {
		log.Printf("[boot] platformassist: ensured agent %s (%d platform tools)", Indicator, len(cat.Tools))
	}
	return nil
}

func ensureTools(ctx context.Context, queries *db.Queries, tools []catalogTool) error {
	for _, t := range tools {
		name := t.Name
		if name == "" {
			continue
		}
		groupID, ok := toolgroups.PlatformGroupForName(name)
		if !ok {
			groupID = toolgroups.UngroupedID
		}
		cfg, err := json.Marshal(t.Config)
		if err != nil {
			return fmt.Errorf("platformassist: encode config %s: %w", name, err)
		}
		desc := pgtype.Text{String: t.Description, Valid: t.Description != ""}
		existing, err := queries.GetToolByName(ctx, name)
		if err != nil {
			if err != pgx.ErrNoRows {
				return fmt.Errorf("platformassist: get tool %s: %w", name, err)
			}
			_, err = queries.CreateTool(ctx, db.CreateToolParams{
				Name:        name,
				ToolType:    "platform",
				Description: desc,
				Config:      cfg,
				Enabled:     t.Enabled,
				GroupID:     groupID,
				Tags:        []string{},
			})
			if err != nil {
				return fmt.Errorf("platformassist: create tool %s: %w", name, err)
			}
			continue
		}
		_, err = queries.UpdateTool(ctx, db.UpdateToolParams{
			ID:          existing.ID,
			Name:        name,
			ToolType:    "platform",
			Description: desc,
			Config:      cfg,
			Enabled:     t.Enabled,
			GroupID:     groupID,
			Tags:        existing.Tags,
		})
		if err != nil {
			return fmt.Errorf("platformassist: update tool %s: %w", name, err)
		}
	}
	return nil
}

func ensureAgent(ctx context.Context, queries *db.Queries, cat catalog) (db.GratiaAgent, bool, error) {
	a := cat.Agent
	llmID := resolvePreferredLLM(ctx, queries, a.PreferredLLM)

	existing, err := queries.GetAgentByIndicator(ctx, a.Indicator)
	if err != nil {
		if err != pgx.ErrNoRows {
			return db.GratiaAgent{}, false, fmt.Errorf("platformassist: get agent: %w", err)
		}
		created, err := queries.CreateAgent(ctx, db.CreateAgentParams{
			Indicator:       a.Indicator,
			Name:            a.Name,
			AgentType:       a.AgentType,
			LLMID:           llmID,
			Description:     textOrNull(a.Description),
			SystemPrompt:    textOrNull(a.SystemPrompt),
			Temperature:     floatOrNull(a.Temperature),
			Enabled:         true,
			KnowledgeIds:    []uuid.UUID{},
			ChatMemoryLimit: int32Or(a.ChatMemoryLimit, 30),
			ContextPolicy:   a.ContextPolicy,
		})
		if err != nil {
			// Concurrent boot (api+worker): another pod may have won the insert.
			if existing, getErr := queries.GetAgentByIndicator(ctx, a.Indicator); getErr == nil {
				return existing, false, nil
			}
			return db.GratiaAgent{}, false, fmt.Errorf("platformassist: create agent: %w", err)
		}
		return created, true, nil
	}

	// Refresh catalog fields; keep existing LLM unless unset.
	keepLLM := existing.LLMID
	if !keepLLM.Valid && llmID.Valid {
		keepLLM = llmID
	}
	updated, err := queries.UpdateAgent(ctx, db.UpdateAgentParams{
		ID:                  existing.ID,
		Name:                a.Name,
		AgentType:           a.AgentType,
		LLMID:               keepLLM,
		Description:         textOrNull(a.Description),
		SystemPrompt:        textOrNull(a.SystemPrompt),
		Temperature:         floatOrNull(a.Temperature),
		Enabled:             existing.Enabled,
		AvatarURL:           existing.AvatarURL,
		KnowledgeIds:        existing.KnowledgeIds,
		ChatMemoryLimit:     int32Or(a.ChatMemoryLimit, existing.ChatMemoryLimit),
		OrchestrationConfig: existing.OrchestrationConfig,
		TokenQuota:          existing.TokenQuota,
		RunBudget:           existing.RunBudget,
		RequireRagCitation:  pgtype.Bool{Bool: existing.RequireRagCitation, Valid: true},
		ReasoningEffort:     existing.ReasoningEffort,
		ContextPolicy:       coalesceBytes(a.ContextPolicy, existing.ContextPolicy),
	})
	if err != nil {
		return db.GratiaAgent{}, false, fmt.Errorf("platformassist: update agent: %w", err)
	}
	return updated, false, nil
}

func ensureGroupBindings(ctx context.Context, queries *db.Queries, agentID uuid.UUID, slugs []string) error {
	for _, slug := range slugs {
		g, err := queries.GetToolGroupBySlug(ctx, slug)
		if err != nil {
			return fmt.Errorf("platformassist: tool group %q: %w", slug, err)
		}
		if err := queries.AddAgentToolGroup(ctx, db.AddAgentToolGroupParams{
			AgentID: agentID,
			GroupID: g.ID,
		}); err != nil {
			return fmt.Errorf("platformassist: bind group %q: %w", slug, err)
		}
	}
	return nil
}

func resolvePreferredLLM(ctx context.Context, queries *db.Queries, preferred string) uuid.NullUUID {
	if preferred != "" {
		if row, err := queries.GetLLMByName(ctx, preferred); err == nil {
			return uuid.NullUUID{UUID: row.ID, Valid: true}
		}
	}
	rows, err := queries.ListLLMs(ctx)
	if err != nil {
		return uuid.NullUUID{}
	}
	for _, row := range rows {
		if row.Enabled {
			return uuid.NullUUID{UUID: row.ID, Valid: true}
		}
	}
	if len(rows) > 0 {
		return uuid.NullUUID{UUID: rows[0].ID, Valid: true}
	}
	return uuid.NullUUID{}
}

func textOrNull(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func floatOrNull(p *float64) pgtype.Float8 {
	if p == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *p, Valid: true}
}

func int32Or(p *int, fallback int32) int32 {
	if p == nil {
		return fallback
	}
	return int32(*p)
}

func coalesceBytes(preferred, fallback []byte) []byte {
	if len(preferred) > 0 && string(preferred) != "null" {
		return preferred
	}
	return fallback
}
