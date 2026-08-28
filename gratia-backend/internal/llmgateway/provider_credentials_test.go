package llmgateway

import (
	"testing"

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
