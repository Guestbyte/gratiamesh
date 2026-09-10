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
	// Public host to avoid the SSRF guard (127.0.0.1 is blocked by design).
	out, err := ValidateWebCreateInput([]byte(`{"seed_urls":["https://example.com/docs/"]}`))
	require.NoError(t, err)
	require.Contains(t, string(out), "example.com")
}

func TestValidateWebCreateInput_RejectsPrivateIP(t *testing.T) {
	// SSRF guard: 127.0.0.1 must be rejected with the blocked-IP error.
	_, err := ValidateWebCreateInput([]byte(`{"seed_urls":["http://127.0.0.1:8080/docs/"]}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "blocked IP")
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
