package knowledgesvc

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseWebCrawlConfig_NormalizesSeeds(t *testing.T) {
	raw := []byte(`{
		"seed_urls": ["https://example.com/docs/"],
		"max_depth": 3,
		"max_pages": 100
	}`)
	cfg, err := ParseWebCrawlConfig(raw)
	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/docs"}, cfg.SeedURLs)
	require.Equal(t, []string{"example.com"}, cfg.AllowedDomains)
	require.Equal(t, 3, cfg.MaxDepth)
	require.Equal(t, 100, cfg.MaxPages)
}

func TestParseWebCrawlConfig_RequiresSeed(t *testing.T) {
	_, err := ParseWebCrawlConfig([]byte(`{"max_depth":1}`))
	require.Error(t, err)
}

func TestValidateWebCreateInput(t *testing.T) {
	out, err := ValidateWebCreateInput([]byte(`{"seed_urls":["https://docs.example.com/"]}`))
	require.NoError(t, err)
	require.Contains(t, string(out), "docs.example.com")
}
