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

func TestNormalizeWebCrawlConfig_UnionsSeedHostsIntoAllowedDomains(t *testing.T) {
	raw := []byte(`{
		"seed_urls": [
			"https://en.wikipedia.org/wiki/2026_FIFA_World_Cup",
			"https://objetos.estaticos-marca.com/rss/futbol/seleccion.xml"
		],
		"allowed_domains": ["en.wikipedia.org"],
		"max_depth": 2,
		"max_pages": 50
	}`)
	cfg, err := ParseWebCrawlConfig(raw)
	require.NoError(t, err)
	require.Contains(t, cfg.AllowedDomains, "en.wikipedia.org")
	require.Contains(t, cfg.AllowedDomains, "objetos.estaticos-marca.com")
}
