package llmcatalog

import (
	"sync"

	"gratia/internal/llmgateway"
)

var (
	defaultSvc     *Service
	defaultSvcOnce sync.Once
)

// DefaultService returns the process-wide catalog service (shared cache).
func DefaultService() *Service {
	defaultSvcOnce.Do(func() {
		defaultSvc = NewService(llmgateway.NewBifrostClient(""))
	})
	return defaultSvc
}

// InvalidateCatalogCache clears upstream catalog cache entries.
func InvalidateCatalogCache() {
	if s := DefaultService(); s != nil && s.cache != nil {
		s.cache.invalidateAll()
	}
}
