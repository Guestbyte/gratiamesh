package knowledgesvc

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCanonicalWebURL(t *testing.T) {
	got, err := CanonicalWebURL("HTTPS://Example.COM/path/?q=1#frag")
	require.NoError(t, err)
	require.Equal(t, "https://example.com/path?q=1", got)
}

func TestSourceURIForWeb(t *testing.T) {
	require.Equal(t, "web:https://example.com/page", SourceURIForWeb("https://example.com/page"))
	require.Equal(t, "https://example.com/page", webURLFromSourceURI("web:https://example.com/page"))
}

func TestFileNameFromWebURL(t *testing.T) {
	require.Equal(t, "index.html", fileNameFromWebURL("https://example.com/"))
	require.Equal(t, "guide.html", fileNameFromWebURL("https://example.com/guide"))
	require.Equal(t, "readme.md", fileNameFromWebURL("https://example.com/readme.md"))
}

func TestResolveLink(t *testing.T) {
	got, err := resolveLink("https://example.com/docs/page.html", "../other")
	require.NoError(t, err)
	require.Equal(t, "https://example.com/other", got)
}
