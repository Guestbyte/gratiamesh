package configbundle

import (
	"context"
	"fmt"
	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func applyLLMs(ctx context.Context, q *db.Queries, defs []LLMDef, mode SecretsMode) error {
	if _, err := validatePoolBundleDefs(ctx, q, defs); err != nil {
		return err
	}
	// Two-pass import: real LLMs first, then Model Pools so member names resolve cleanly.
	ordered := make([]LLMDef, 0, len(defs))
	for _, d := range defs {
		if !isPoolDef(d) {
			ordered = append(ordered, d)
		}
	}
	for _, d := range defs {
		if isPoolDef(d) {
			ordered = append(ordered, d)
		}
	}
	for _, d := range ordered {
		extra := mapJSON(d.Extra)
		quota := mapJSON(d.TokenQuota)
		// Since migration 00094 llms carry no secrets: d.APIKey (legacy
		// bundles) is ignored; the provider credential owns the key.
		params := db.CreateLLMParams{
			Name:            d.Name,
			Provider:        d.Provider,
			ModelName:       d.ModelName,
			BaseURL:         textOrNull(d.BaseURL),
			Enabled:         d.Enabled,
			Extra:           extra,
			TokenQuota:      quota,
			ReasoningEffort: textOrNull(d.ReasoningEffort),
		}
		if d.MaxInputTokens != nil {
			params.MaxInputTokens = pgtype.Int4{Int32: *d.MaxInputTokens, Valid: true}
		}
		if d.MaxOutputTokens != nil {
			params.MaxOutputTokens = pgtype.Int4{Int32: *d.MaxOutputTokens, Valid: true}
		}
		if d.Temperature != nil {
			params.Temperature = pgtype.Float8{Float64: *d.Temperature, Valid: true}
		}
		existing, err := q.GetLLMByName(ctx, d.Name)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if isPoolDef(d) {
			var exPtr *db.GratiaLLM
			if err == nil {
				exPtr = &existing
			}
			resolvedExtra, rerr := resolvePoolExtraForApply(ctx, q, d, exPtr)
			if rerr != nil {
				return rerr
			}
			params.Provider = "gratia"
			params.ModelName = d.Name
			params.Extra = resolvedExtra
		}
		if err == pgx.ErrNoRows {
			if _, err := q.CreateLLM(ctx, params); err != nil {
				return fmt.Errorf("create llm %s: %w", d.Name, err)
			}
			continue
		}
		up := db.UpdateLLMParams{
			ID:              existing.ID,
			Name:            params.Name,
			Provider:        params.Provider,
			ModelName:       params.ModelName,
			BaseURL:         params.BaseURL,
			Enabled:         params.Enabled,
			MaxInputTokens:  params.MaxInputTokens,
			MaxOutputTokens: params.MaxOutputTokens,
			Temperature:     params.Temperature,
			Extra:           params.Extra,
			TokenQuota:      params.TokenQuota,
			ReasoningEffort: params.ReasoningEffort,
		}
		if _, err := q.UpdateLLM(ctx, up); err != nil {
			return fmt.Errorf("update llm %s: %w", d.Name, err)
		}
	}
	return nil
}
