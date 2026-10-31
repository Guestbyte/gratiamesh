package llmgateway

import (
	"fmt"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

func TestResolveLLMAPIKeyFromProvider(t *testing.T) {
	q, ctx := setupTestDB(t)
	name := fmt.Sprintf("cred-test-%d", time.Now().UnixNano())
	provider, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:     name,
		Kind:     "openrouter",
		Config:   []byte("{}"),
		Enabled:  true,
		Upstream: UpstreamBifrost,
		APIKey:   pgtype.Text{String: "sk-shared", Valid: true},
	})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	cleanupProvider(t, q, provider.ID)

	got, err := ResolveLLMAPIKey(ctx, q, db.GratiaLLM{Name: "child", Provider: name})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got.Value != "sk-shared" || !got.FromProvider {
		t.Fatalf("got=%+v", got)
	}
}

func TestResolveLLMAPIKeyDisabledProvider(t *testing.T) {
	q, ctx := setupTestDB(t)
	name := fmt.Sprintf("cred-disabled-%d", time.Now().UnixNano())
	provider, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:     name,
		Kind:     "openrouter",
		Config:   []byte("{}"),
		Enabled:  false,
		Upstream: UpstreamBifrost,
		APIKey:   pgtype.Text{String: "sk-shared", Valid: true},
	})
	require.NoError(t, err)
	cleanupProvider(t, q, provider.ID)

	_, err = ResolveLLMAPIKey(ctx, q, db.GratiaLLM{Name: "child", Provider: name})
	require.Error(t, err)
	require.Contains(t, err.Error(), "disabled")
}

func TestResolveLLMAPIKeyNoCredential(t *testing.T) {
	q, ctx := setupTestDB(t)
	name := fmt.Sprintf("cred-missing-%d", time.Now().UnixNano())
	_, err := ResolveLLMAPIKey(ctx, q, db.GratiaLLM{Name: "child", Provider: name})
	require.Error(t, err)
	require.Contains(t, err.Error(), "no shared provider credential")
}
