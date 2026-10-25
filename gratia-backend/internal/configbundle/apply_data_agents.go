package configbundle

import (
	"context"
	"fmt"
	"gratia/internal/datasources"
	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
)

func applyDataAgents(ctx context.Context, q *db.Queries, defs []DataAgentDef, mode SecretsMode) error {
	for _, d := range defs {
		llm, err := q.GetLLMByName(ctx, d.LLMName)
		if err != nil {
			return fmt.Errorf("data_agent %s: llm %q: %w", d.Indicator, d.LLMName, err)
		}
		cfg := mapJSON(d.SourceConfig)
		val := mapJSON(d.SQLValidatorConfig)
		existing, err := q.GetDataAgentByIndicator(ctx, d.Indicator)
		if err == pgx.ErrNoRows {
			_, err = q.CreateDataAgent(ctx, db.CreateDataAgentParams{
				Name: d.Name, Indicator: d.Indicator, Description: textOrNull(d.Description),
				SourceType: d.SourceType, SourceConfig: cfg, LLMID: llm.ID,
				SQLValidatorConfig: val, Enabled: d.Enabled,
			})
			if err != nil {
				return fmt.Errorf("create data_agent %s: %w", d.Indicator, err)
			}
			continue
		}
		if err != nil {
			return err
		}
		if mode == SecretsOmit {
			merged, merr := datasources.MergeSecrets(cfg, existing.SourceConfig)
			if merr == nil {
				cfg = merged
			} else {
				cfg = existing.SourceConfig
			}
		}
		_, err = q.UpdateDataAgent(ctx, db.UpdateDataAgentParams{
			ID: existing.ID, Name: d.Name, Description: textOrNull(d.Description),
			SourceType: d.SourceType, SourceConfig: cfg, LLMID: llm.ID,
			SQLValidatorConfig: val, Enabled: d.Enabled,
		})
		if err != nil {
			return fmt.Errorf("update data_agent %s: %w", d.Indicator, err)
		}
	}
	return nil
}
