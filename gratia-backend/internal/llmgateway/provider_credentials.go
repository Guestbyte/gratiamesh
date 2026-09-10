package llmgateway

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ResolvedAPIKey holds the effective secret and whether it comes from llm_providers.
type ResolvedAPIKey struct {
	Value      string
	FromProvider bool
	ProviderID   string
}

// ResolveLLMAPIKey returns the LLM row secret or the shared llm_providers.api_key fallback.
func ResolveLLMAPIKey(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (ResolvedAPIKey, error) {
	if llm.APIKey.Valid && strings.TrimSpace(llm.APIKey.String) != "" {
		return ResolvedAPIKey{Value: strings.TrimSpace(llm.APIKey.String)}, nil
	}
	providerName := BifrostProviderName(llm.Provider)
	if providerName == "" {
		return ResolvedAPIKey{}, fmt.Errorf("llm %s: provider is required", llm.Name)
	}
	p, err := q.GetLLMProviderByName(ctx, providerName)
	if err != nil {
		if err == pgx.ErrNoRows {
			return ResolvedAPIKey{}, fmt.Errorf("llm %s: api_key is required (no shared provider credential for %q)", llm.Name, providerName)
		}
		return ResolvedAPIKey{}, fmt.Errorf("resolve provider credential: %w", err)
	}
	if !p.Enabled {
		return ResolvedAPIKey{}, fmt.Errorf("llm %s: provider %q is disabled", llm.Name, providerName)
	}
	if !p.APIKey.Valid || strings.TrimSpace(p.APIKey.String) == "" {
		return ResolvedAPIKey{}, fmt.Errorf("llm %s: api_key is required (provider %q has no shared credential)", llm.Name, providerName)
	}
	return ResolvedAPIKey{
		Value:        strings.TrimSpace(p.APIKey.String),
		FromProvider: true,
		ProviderID:   p.ID.String(),
	}, nil
}

// llmWithResolvedKey returns a shallow copy of llm with api_key filled for Bifrost sync.
func llmWithResolvedKey(llm db.GratiaLLM, key ResolvedAPIKey) db.GratiaLLM {
	if key.Value == "" {
		return llm
	}
	llm.APIKey = pgtype.Text{String: key.Value, Valid: true}
	return llm
}
