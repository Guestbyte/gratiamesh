package knowledgesvc

import (
	"sync"

	"gratia/internal/extraction"
)

var (
	defaultRegistryMu sync.Mutex
	defaultRegistry   extraction.Registry
)

// SetRegistry installs a custom registry. Intended for tests that want to
// swap the in-process stack for a fake; production code calls
// DefaultRegistry() which lazily wires the production TikaClient on first
// use.
func SetRegistry(r extraction.Registry) {
	defaultRegistryMu.Lock()
	defer defaultRegistryMu.Unlock()
	defaultRegistry = r
}

// DefaultRegistry returns the package-wide Extractor registry, building it
// lazily on first use. The same instance is returned on subsequent calls.
func DefaultRegistry() extraction.Registry {
	defaultRegistryMu.Lock()
	defer defaultRegistryMu.Unlock()
	if defaultRegistry == nil {
		defaultRegistry = extraction.NewDefaultRegistry(extraction.NewTikaClient())
	}
	return defaultRegistry
}
