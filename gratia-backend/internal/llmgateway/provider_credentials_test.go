package llmgateway

import (
	"fmt"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

func TestLLMWithResolvedKey(t *testing.T) {
	llm := db.GratiaLLM{Name: "test"}
	got := llmWithResolvedKey(llm, ResolvedAPIKey{Value: "secret"})
	require.True(t, got.APIKey.Valid)
	require.Equal(t, "secret", got.APIKey.String)
}

func TestLLMWithResolvedKeyEmpty(t *testing.T) {
	llm := db.GratiaLLM{Name: "test", APIKey: pgtype.Text{String: "keep", Valid: true}}
	got := llmWithResolvedKey(llm, ResolvedAPIKey{})
	require.Equal(t, "keep", got.APIKey.String)
}

func TestResolveLLMAPIKeyFromProvider(t *testing.T) {
	q, ctx := setupTestDB(t)
	name := fmt.Sprintf("cred-test-%d", time.Now().UnixNano())
	provider, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:    name,
		Kind:    "openrouter",
		Config:  []byte("{}"),
		Enabled: true,
		APIKey:  pgtype.Text{String: "sk-shared", Valid: true},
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
