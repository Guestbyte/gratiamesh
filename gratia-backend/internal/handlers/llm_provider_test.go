package handlers

import (
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNormalizeLLMProviderKind(t *testing.T) {
	require.Equal(t, "openrouter", normalizeLLMProviderKind("", "openrouter"))
	require.Equal(t, "gemini", normalizeLLMProviderKind("gemini", "openrouter"))
}

func TestIsValidLLMProviderKind(t *testing.T) {
	require.True(t, isValidLLMProviderKind("openrouter"))
	require.False(t, isValidLLMProviderKind("unknown-vendor"))
}

func TestDefaultProviderProbeModel(t *testing.T) {
	require.Equal(t, "openai/gpt-4o-mini", defaultProviderProbeModel(db.GratiaLLMProvider{Kind: "openrouter"}))
	require.Equal(t, "gpt-4o-mini", defaultProviderProbeModel(db.GratiaLLMProvider{Kind: "openai"}))
	require.Equal(t, "", defaultProviderProbeModel(db.GratiaLLMProvider{Kind: "anthropic"}))
}

func TestPickLLMsForProviderProbe_prefersCatalogModelOverE2EPlaceholder(t *testing.T) {
	junk := db.GratiaLLM{
		ID:        uuid.New(),
		Name:      "v2-model-123",
		Provider:  "openrouter",
		ModelName: "gpt-4o-test",
		Enabled:   true,
	}
	good := db.GratiaLLM{
		ID:        uuid.New(),
		Name:      "deepseek-v4-flash",
		Provider:  "openrouter",
		ModelName: "deepseek/deepseek-v4-flash",
		Enabled:   true,
	}
	picked := pickLLMsForProviderProbe([]db.GratiaLLM{junk, good}, "openrouter")
	require.Len(t, picked, 2)
	require.Equal(t, "deepseek-v4-flash", picked[0].Name)
}
