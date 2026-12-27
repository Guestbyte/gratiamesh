package llmgateway

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmutil"

	"github.com/google/uuid"
)

// LLMSyncer is the CRUD-trigger interface used by the handlers/llm.go
// flow: after every Create/Update/Delete on gratia.llms it calls the
// matching After* method to keep Bifrost in sync.
//
// Kept as a thin struct (vs. free functions) so the handler can mock it
// in tests by providing a different Client (or a nil client to skip).
type LLMSyncer struct {
	Client *BifrostClient
}

// NewLLMSyncer constructs a syncer wired to the configured Bifrost URL.
// A nil Client field means "Bifrost unavailable"; the AfterDelete branch
// gracefully no-ops in that case so a CRUD operation never blocks on
// gateway connectivity.
func NewLLMSyncer() *LLMSyncer {
	gw, ok := NewBifrostClient(BifrostHTTPBase()).(*BifrostClient)
	if !ok {
		return &LLMSyncer{}
	}
	return &LLMSyncer{Client: gw}
}

// Sync forwards to BifrostClient.SyncLLM, returning a clear error when
// the syncer wasn't initialised. Used by both AfterCreate and AfterUpdate.
func (s *LLMSyncer) Sync(ctx context.Context, q *db.Queries, llm db.GratiaLLM) error {
	// Decisions use OpenRouter /api/alpha/decisions — never Bifrost chat keys.
	if llmutil.IsDecisions(llm.Extra) || IsPoolLLM(llm) {
		return nil
	}
	direct, err := ProviderUsesDirectUpstream(ctx, q, llm.Provider)
	if err == nil && direct {
		return nil
	}
	if s.Client == nil {
		return fmt.Errorf("bifrost client not available")
	}
	return s.Client.SyncLLM(ctx, q, llm)
}

func (s *LLMSyncer) AfterCreate(ctx context.Context, q *db.Queries, llm db.GratiaLLM) error {
	return s.Sync(ctx, q, llm)
}

// AfterUpdate syncs the row to Bifrost. When previousProvider is non-empty
// and resolves to a different canonical Bifrost provider than the row's
// current one, the orphan key under the old provider is removed first.
// Bifrost's key store treats the key id as globally unique across
// providers, so leaving the old key alive triggers a 500 collision on
// the new PUT (see issue: "a record with this id already exists").
func (s *LLMSyncer) AfterUpdate(ctx context.Context, q *db.Queries, llm db.GratiaLLM, previousProvider string) error {
	if s.Client != nil && previousProvider != "" {
		prev := BifrostProviderName(previousProvider)
		curr := BifrostProviderName(llm.Provider)
		if prev != "" && prev != curr {
			s.Client.cleanupOrphanKeyForProvider(ctx, previousProvider, llm.ID.String(), strings.TrimSpace(llm.Name))
		}
	}
	return s.Sync(ctx, q, llm)
}

// AfterDelete tries to remove the matching Bifrost key. Returning nil
// when Client is unset is intentional: a missing Bifrost shouldn't
// prevent a DB delete from completing.
func (s *LLMSyncer) AfterDelete(ctx context.Context, llm db.GratiaLLM) error {
	if s.Client == nil || llmutil.IsDecisions(llm.Extra) || IsPoolLLM(llm) {
		return nil
	}
	return s.Client.DeleteLLMFromBifrost(ctx, llm)
}

// ResolveLLMID returns the LLM row for an agent. Kept here (next to the
// sync code) because callers that need the LLM reference also typically
// need to trigger a sync.
func ResolveLLMID(agent db.GratiaAgent) uuid.NullUUID {
	return agent.LLMID
}
