package llmcatalog

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCatalogCacheHitMiss(t *testing.T) {
	c := newCatalogCache(50 * time.Millisecond)
	p := ListParams{Provider: "openrouter", PageSize: 10}
	want := ListResult{Provider: "openrouter", Data: []CatalogEntry{{ProviderModelID: "m1"}}}

	_, ok := c.get(cacheKey(p))
	require.False(t, ok)

	c.set(cacheKey(p), want)
	got, ok := c.get(cacheKey(p))
	require.True(t, ok)
	require.Equal(t, want.Provider, got.Provider)
	require.Len(t, got.Data, 1)

	time.Sleep(60 * time.Millisecond)
	_, ok = c.get(cacheKey(p))
	require.False(t, ok)
}

func TestCatalogCacheKeySeparatesFilters(t *testing.T) {
	base := ListParams{Provider: "openrouter"}
	withQuery := ListParams{Provider: "openrouter", Query: "gpt"}
	require.NotEqual(t, cacheKey(base), cacheKey(withQuery))
}

func TestCatalogCacheInvalidateAll(t *testing.T) {
	c := newCatalogCache(time.Minute)
	p := ListParams{Provider: "openrouter"}
	want := ListResult{Provider: "openrouter"}
	c.set(cacheKey(p), want)
	c.invalidateAll()
	_, ok := c.get(cacheKey(p))
	require.False(t, ok)
}

func TestStoreListCacheSkipsFilteredPages(t *testing.T) {
	s := &Service{cache: newCatalogCache(time.Minute)}
	filtered := ListParams{Provider: "openrouter", Query: "x"}
	unfiltered := ListParams{Provider: "openrouter"}

	s.storeListCache(filtered, ListResult{Provider: "openrouter"})
	_, ok := s.cache.get(cacheKey(filtered))
	require.False(t, ok)

	page := ListResult{Provider: "openrouter", Data: []CatalogEntry{{ProviderModelID: "a"}}}
	s.storeListCache(unfiltered, page)
	got, ok := s.cache.get(cacheKey(unfiltered))
	require.True(t, ok)
	require.Equal(t, "a", got.Data[0].ProviderModelID)
}
