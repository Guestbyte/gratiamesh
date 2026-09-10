package knowledgesvc

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseRSS2Links(t *testing.T) {
	raw := []byte(`<?xml version="1.0"?>
<rss version="2.0"><channel>
<item><link>https://www.marca.com/futbol/1.html</link></item>
<item><link>https://www.marca.com/futbol/2.html</link></item>
</channel></rss>`)
	links := parseRSS2Links(raw)
	require.Len(t, links, 2)
	require.Equal(t, "https://www.marca.com/futbol/1.html", links[0])
}

func TestIsFeedContent(t *testing.T) {
	require.True(t, isFeedContent("https://example.com/rss.xml", "application/rss+xml", []byte("<rss><channel></channel></rss>")))
	require.False(t, isFeedContent("https://example.com/page", "text/html", []byte("<html></html>")))
}

func TestEnsureAllowedHostAddsMarcaFromFeedLinks(t *testing.T) {
	cfg := WebCrawlConfig{AllowedDomains: []string{"objetos.estaticos-marca.com"}}
	cfg.ensureAllowedHost("www.marca.com")
	require.Contains(t, cfg.AllowedDomains, "marca.com")
}
