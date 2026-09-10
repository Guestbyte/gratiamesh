package llmcatalog

import (
	"sync"
	"time"
)

const defaultCatalogCacheTTL = 30 * time.Minute

type cacheEntry struct {
	value     ListResult
	expiresAt time.Time
}

type catalogCache struct {
	mu   sync.RWMutex
	ttl  time.Duration
	data map[string]cacheEntry
}

func newCatalogCache(ttl time.Duration) *catalogCache {
	if ttl <= 0 {
		ttl = defaultCatalogCacheTTL
	}
	return &catalogCache{ttl: ttl, data: make(map[string]cacheEntry)}
}

func (c *catalogCache) get(key string) (ListResult, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	entry, ok := c.data[key]
	if !ok || time.Now().After(entry.expiresAt) {
		return ListResult{}, false
	}
	return entry.value, true
}

func (c *catalogCache) set(key string, value ListResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[key] = cacheEntry{value: value, expiresAt: time.Now().Add(c.ttl)}
}

func (c *catalogCache) invalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = make(map[string]cacheEntry)
}

func cacheKey(p ListParams) string {
	reg := "any"
	if p.Registered != nil {
		if *p.Registered {
			reg = "true"
		} else {
			reg = "false"
		}
	}
	return p.Provider + "|" + p.Query + "|" + p.Capability + "|" + reg + "|" + p.PageToken
}
