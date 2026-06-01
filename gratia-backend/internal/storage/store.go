package storage

import (
	"context"
	"fmt"
	"io"
	"log"
	"path"
	"strings"
)

// Purpose prefixes inside the configured bucket.
const (
	PrefixKnowledge = "knowledge"
	PrefixBranding  = "branding"
	PrefixChat      = "chat"
	PrefixAgents    = "agents"
)

// Store abstracts S3-compatible object storage.
type Store interface {
	Enabled() bool
	EnsureBucket(ctx context.Context) error
	Put(ctx context.Context, objectKey, contentType string, body []byte) error
	Get(ctx context.Context, objectKey string) ([]byte, string, error)
	Delete(ctx context.Context, objectKey string) error
}

var defaultStore Store = &noopStore{}

// Default returns the process-wide object store.
func Default() Store {
	return defaultStore
}

// InitFromEnv configures the default store from environment variables.
func InitFromEnv(ctx context.Context) error {
	cfg := ConfigFromEnv()
	if !cfg.Enabled {
		log.Printf("[storage] S3 disabled (set S3_ENDPOINT to enable SeaweedFS)")
		defaultStore = &noopStore{}
		return nil
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return fmt.Errorf("storage: S3_ACCESS_KEY and S3_SECRET_KEY required when S3_ENDPOINT is set")
	}
	s, err := NewS3Store(cfg)
	if err != nil {
		return err
	}
	if err := s.EnsureBucket(ctx); err != nil {
		return fmt.Errorf("storage ensure bucket: %w", err)
	}
	defaultStore = s
	log.Printf("[storage] S3 ready endpoint=%s bucket=%s", cfg.Endpoint, cfg.Bucket)
	return nil
}

// SetDefault replaces the default store (tests).
func SetDefault(s Store) {
	defaultStore = s
}

// NoopStore returns a disabled store (tests).
func NoopStore() Store {
	return &noopStore{}
}

// Key builds a safe object key: prefix/id/rest.
func Key(prefix, id, filename string) string {
	base := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	if base == "" || base == "." {
		base = "file"
	}
	base = sanitizeFilename(base)
	return path.Join(prefix, id, base)
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "._")
	if out == "" {
		return "file"
	}
	return out
}

type noopStore struct{}

func (n *noopStore) Enabled() bool { return false }

func (n *noopStore) EnsureBucket(context.Context) error { return nil }

func (n *noopStore) Put(context.Context, string, string, []byte) error {
	return ErrDisabled
}

func (n *noopStore) Get(context.Context, string) ([]byte, string, error) {
	return nil, "", ErrDisabled
}

func (n *noopStore) Delete(context.Context, string) error {
	return ErrDisabled
}

// ErrDisabled is returned when object storage is not configured.
var ErrDisabled = fmt.Errorf("object storage disabled")

// ReadAll reads a limited stream.
func ReadAll(r io.Reader, max int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, max))
}
