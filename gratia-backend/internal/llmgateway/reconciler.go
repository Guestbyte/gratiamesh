package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

func (c *BifrostClient) ReconcileAll(ctx context.Context, q *db.Queries) ([]ProviderStatus, error) {
	providers, err := q.ListLLMProviders(ctx)
	if err != nil {
		return nil, fmt.Errorf("list providers from db: %w", err)
	}

	statuses := make([]ProviderStatus, 0, len(providers))
	for _, p := range providers {
		if !p.Enabled || strings.TrimSpace(p.Name) == "" {
			log.Printf("WARN [Bifrost] skipping provider %s (%q): disabled or unnamed", p.ID, p.Name)
			statuses = append(statuses, ProviderStatus{Name: p.Name, Kind: p.Kind, Enabled: p.Enabled})
			continue
		}
		if normalizeUpstream(p.Upstream) == UpstreamDirect {
			statuses = append(statuses, ProviderStatus{
				Name:     p.Name,
				Kind:     p.Kind,
				Enabled:  p.Enabled,
				Healthy:  true,
				LastSync: time.Now(),
			})
			continue
		}
		spec := ProviderSpec{
			Provider:         BifrostProviderName(p.Name),
			BaseProviderType: p.Kind,
		}
		if err := json.Unmarshal(p.Config, &spec.NetworkConfig); err != nil {
			statuses = append(statuses, ProviderStatus{
				Name: p.Name, Enabled: p.Enabled, Healthy: false, LastSync: time.Time{},
			})
			continue
		}

		if err := c.EnsureProvider(ctx, spec); err != nil {
			s := ProviderStatus{Name: p.Name, Kind: p.Kind, Enabled: p.Enabled, Healthy: false, LastSync: time.Time{}}
			statuses = append(statuses, s)
			continue
		}

		_ = q.UpdateLLMProviderLastSynced(ctx, p.ID)

		statuses = append(statuses, ProviderStatus{
			Name:     p.Name,
			Kind:     p.Kind,
			Enabled:  p.Enabled,
			Healthy:  true,
			LastSync: time.Now(),
		})
	}

	return statuses, nil
}

func (c *BifrostClient) Reconcile(ctx context.Context, q *db.Queries, providerID uuid.UUID) (ProviderStatus, error) {
	p, err := q.GetLLMProviderByID(ctx, providerID)
	if err != nil {
		return ProviderStatus{}, fmt.Errorf("get provider: %w", err)
	}
	if normalizeUpstream(p.Upstream) == UpstreamDirect {
		return ProviderStatus{
			Name:     p.Name,
			Kind:     p.Kind,
			Enabled:  p.Enabled,
			Healthy:  true,
			LastSync: time.Now(),
		}, nil
	}

	spec := ProviderSpec{
		Provider:         BifrostProviderName(p.Name),
		BaseProviderType: p.Kind,
	}
	if err := json.Unmarshal(p.Config, &spec.NetworkConfig); err != nil {
		return ProviderStatus{Name: p.Name, Healthy: false}, fmt.Errorf("unmarshal config: %w", err)
	}

	if err := c.EnsureProvider(ctx, spec); err != nil {
		return ProviderStatus{Name: p.Name, Kind: p.Kind, Enabled: p.Enabled, Healthy: false}, fmt.Errorf("ensure provider: %w", err)
	}

	_ = q.UpdateLLMProviderLastSynced(ctx, p.ID)

	return ProviderStatus{
		Name:     p.Name,
		Kind:     p.Kind,
		Enabled:  p.Enabled,
		Healthy:  true,
		LastSync: time.Now(),
	}, nil
}
