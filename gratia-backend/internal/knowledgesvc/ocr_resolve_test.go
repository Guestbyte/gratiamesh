package knowledgesvc

import (
	"testing"

	"gratia/internal/db"
	"gratia/internal/extraction"

	"github.com/stretchr/testify/require"
)

func TestResolveOCREnabled(t *testing.T) {
	cfg := extraction.DefaultOCRConfig(extraction.OCRConfig{
		SkipGlobs: []string{"*.gif"},
	})

	k := db.GratiaKnowledge{ExtractionOcrMode: "inherit"}
	ok, reason := ResolveOCREnabled(k, true, cfg, "a.png", "s3:a.png", false)
	require.True(t, ok)
	require.Empty(t, reason)

	ok, reason = ResolveOCREnabled(k, false, cfg, "a.png", "", false)
	require.False(t, ok)
	require.Equal(t, extraction.OCRSkipDisabled, reason)

	k.ExtractionOcrMode = "off"
	ok, reason = ResolveOCREnabled(k, true, cfg, "a.png", "", false)
	require.False(t, ok)
	require.Equal(t, extraction.OCRSkipDisabled, reason)

	k.ExtractionOcrMode = "on"
	ok, reason = ResolveOCREnabled(k, false, cfg, "a.png", "", false)
	require.True(t, ok)

	ok, reason = ResolveOCREnabled(k, true, cfg, "x.gif", "", false)
	require.False(t, ok)
	require.Equal(t, extraction.OCRSkipGlob, reason)

	ok, reason = ResolveOCREnabled(k, true, cfg, "a.png", "", true)
	require.False(t, ok)
	require.Equal(t, extraction.OCRSkipJobFlag, reason)
}
