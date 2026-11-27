package llmgateway

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
)

// ResolvedAPIKey holds the effective secret and whether it comes from llm_providers.
type ResolvedAPIKey struct {
	Value        string
	FromProvider bool
	ProviderID   string
}

// ResolveLLMAPIKey returns the shared llm_providers.api_key for the LLM's provider.
//
// Since migration 00094 secrets live ONLY on gratia.llm_providers; a model
// never carries its own key. Every caller (Bifrost sync, direct upstream
// chat, probes) resolves the credential here, by provider name.
func ResolveLLMAPIKey(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (ResolvedAPIKey, error) {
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
	plain, err := OpenAPIKey(ctx, p)
	if err != nil {
		return ResolvedAPIKey{}, fmt.Errorf("llm %s: provider %q credential cannot be opened: %w", llm.Name, providerName, err)
	}
	if strings.TrimSpace(plain) == "" {
		return ResolvedAPIKey{}, fmt.Errorf("llm %s: api_key is required (provider %q has no shared credential)", llm.Name, providerName)
	}
	return ResolvedAPIKey{
		Value:        strings.TrimSpace(plain),
		FromProvider: true,
		ProviderID:   p.ID.String(),
	}, nil
}
