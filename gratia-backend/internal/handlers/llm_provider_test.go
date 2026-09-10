package handlers

import (
	"testing"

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
