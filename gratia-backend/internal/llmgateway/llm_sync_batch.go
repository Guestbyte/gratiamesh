package llmgateway

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/sync/errgroup"
)

const defaultBifrostSyncConcurrency = 4

// DefaultBifrostSyncConcurrency returns the worker pool size for bulk LLM sync.
func DefaultBifrostSyncConcurrency() int {
	return defaultBifrostSyncConcurrency
}

// SyncAllLLMsResult summarizes a bulk Bifrost sync run.
type SyncAllLLMsResult struct {
	Total     int `json:"total"`
	Synced    int `json:"synced"`
	Skipped   int `json:"skipped"`
	Failed    int `json:"failed"`
	HTTPCalls int `json:"http_calls_estimate"`
}

// SyncAllLLMsOptions tunes bulk reconcile behaviour.
type SyncAllLLMsOptions struct {
	SkipUnchanged bool
	Concurrency   int
}

// LLMNeedsBifrostResync is true when the row changed since the last successful Bifrost sync.
func LLMNeedsBifrostResync(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (bool, error) {
	st, err := q.GetBifrostSyncState(ctx, db.GetBifrostSyncStateParams{
		EntityType: "llm",
		EntityID:   llm.ID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, nil
		}
		return true, err
	}
	return llmNeedsResyncByTimestamps(llm.UpdatedAt, st.LastSyncedAt, st.SyncStatus), nil
}

func llmNeedsResyncByTimestamps(llmUpdated, lastSynced pgtype.Timestamptz, syncStatus string) bool {
	if syncStatus != "synced" {
		return true
	}
	if !llmUpdated.Valid || !lastSynced.Valid {
		return true
	}
	return llmUpdated.Time.After(lastSynced.Time)
}

// SyncAllLLMs reconciles gratia.llms rows to Bifrost with batching and optional skip-unchanged.
func (c *BifrostClient) SyncAllLLMs(ctx context.Context, q *db.Queries, opts SyncAllLLMsOptions) (SyncAllLLMsResult, error) {
	var res SyncAllLLMsResult
	llms, err := q.ListLLMs(ctx)
	if err != nil {
		return res, err
	}
	res.Total = len(llms)
	if len(llms) == 0 {
		return res, nil
	}

	providers, err := q.ListLLMProviders(ctx)
	if err != nil {
		return res, err
	}
	disabled := map[string]bool{}
	for _, p := range providers {
		if !p.Enabled {
			disabled[BifrostProviderName(p.Name)] = true
		}
	}

	realLLMs := make([]db.GratiaLLM, 0, len(llms))
	for _, llm := range llms {
		provider := BifrostProviderName(llm.Provider)
		reason := ""
		switch {
		case IsPoolLLM(llm):
			reason = "virtual pool model"
		case provider == "":
			reason = "no provider"
		case disabled[provider]:
			reason = "provider is disabled"
		}
		if reason != "" {
			log.Printf("WARN [Bifrost] skipping llm %s (%q): %s", llm.ID, llm.Name, reason)
			res.Skipped++
			continue
		}
		realLLMs = append(realLLMs, llm)
	}
	toSync := realLLMs
	if opts.SkipUnchanged {
		toSync = make([]db.GratiaLLM, 0, len(llms))
		for _, llm := range realLLMs {
			needs, err := LLMNeedsBifrostResync(ctx, q, llm)
			if err != nil {
				return res, err
			}
			if !needs {
				res.Skipped++
				continue
			}
			toSync = append(toSync, llm)
		}
		if len(toSync) == 0 {
			return res, nil
		}
	}

	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = defaultBifrostSyncConcurrency
	}

	keysCache := c.prefetchProviderKeys(ctx, toSync)
	res.HTTPCalls += len(keysCache)

	ensured := make(map[string]struct{})
	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(concurrency)

	for _, llm := range toSync {
		llm := llm
		g.Go(func() error {
			if err := c.syncLLMBatch(gctx, q, llm, keysCache, ensured, &mu); err != nil {
				return err
			}
			mu.Lock()
			res.Synced++
			res.HTTPCalls += 2
			mu.Unlock()
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		res.Failed = res.Total - res.Skipped - res.Synced
		return res, err
	}
	return res, nil
}

func (c *BifrostClient) prefetchProviderKeys(ctx context.Context, llms []db.GratiaLLM) map[string][]providerKeyRow {
	aliases := make(map[string]struct{})
	for _, llm := range llms {
		for _, p := range BifrostProviderCleanupNames(llm.Provider) {
			aliases[p] = struct{}{}
		}
	}
	out := make(map[string][]providerKeyRow, len(aliases))
	for p := range aliases {
		keys, err := c.listProviderKeys(ctx, p)
		if err == nil {
			out[p] = keys
		}
	}
	return out
}

func (c *BifrostClient) syncLLMBatch(
	ctx context.Context,
	q *db.Queries,
	llm db.GratiaLLM,
	keysCache map[string][]providerKeyRow,
	ensured map[string]struct{},
	mu *sync.Mutex,
) error {
	provider := BifrostProviderName(llm.Provider)
	if provider == "" {
		return fmt.Errorf("llm %s: provider is required", llm.Name)
	}
	modelName := EffectiveModelName(llm.ModelName, llm.Name)
	if modelName == "" {
		return fmt.Errorf("llm %s: model_name is required", llm.Name)
	}
	resolved, err := ResolveLLMAPIKey(ctx, q, llm)
	if err != nil {
		return err
	}

	mu.Lock()
	_, ok := ensured[provider]
	mu.Unlock()
	if !ok {
		spec := providerSpecFromLLM(llm)
		if err := c.EnsureProvider(ctx, spec); err != nil {
			recordSyncFailure(ctx, q, llm.ID, err)
			return err
		}
		mu.Lock()
		ensured[provider] = struct{}{}
		mu.Unlock()
	}

	c.cleanupBifrostKeysBeforeSyncCached(ctx, llm, keysCache)

	if err := c.putOrPostKey(ctx, provider, llm, modelName, resolved.Value); err != nil {
		recordSyncFailure(ctx, q, llm.ID, err)
		return err
	}

	_, _ = q.CreateBifrostSyncState(ctx, db.CreateBifrostSyncStateParams{
		EntityType:  "llm",
		EntityID:    llm.ID,
		BifrostName: pgtype.Text{String: provider, Valid: true},
		SyncStatus:  "synced",
	})
	return nil
}
