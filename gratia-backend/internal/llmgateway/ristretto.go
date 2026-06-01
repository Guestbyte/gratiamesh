package llmgateway

import (
	"time"

	"github.com/dgraph-io/ristretto"
)

type ristrettoCache struct {
	c *ristretto.Cache
}

func newRistrettoCache() (*ristrettoCache, error) {
	cache, err := ristretto.NewCache(&ristretto.Config{
		NumCounters: 1e4,
		MaxCost:     1e6,
		BufferItems: 64,
	})
	if err != nil {
		return nil, err
	}
	return &ristrettoCache{c: cache}, nil
}

func (r *ristrettoCache) Get(key string) ([]Model, bool) {
	val, found := r.c.Get(key)
	if !found {
		return nil, false
	}
	models, ok := val.([]Model)
	return models, ok
}

func (r *ristrettoCache) Set(key string, models []Model, ttl time.Duration) {
	r.c.SetWithTTL(key, models, 1, ttl)
}

func (r *ristrettoCache) Invalidate(key string) {
	r.c.Del(key)
}
