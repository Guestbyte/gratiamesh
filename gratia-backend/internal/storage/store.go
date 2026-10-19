package storage

import (
	"context"
	"fmt"
	"io"
	"log"
	"path"
	"strings"
	"sync"
	"time"
)

// Purpose prefixes inside the configured bucket.
const (
	PrefixKnowledge = "knowledge"
	PrefixBranding  = "branding"
	PrefixChat      = "chat"
	PrefixAgents    = "agents"
	PrefixLlms      = "llms"
	PrefixExports   = "exports"
	PrefixUserDocs  = "userdocs"
)

// PrefixLister is implemented by the S3 store. The noop store does not list.
type PrefixLister interface {
	ListPrefix(ctx context.Context, prefix string, limit int) ([]string, error)
	Exists(ctx context.Context, objectKey string) (bool, error)
}

// Store abstracts S3-compatible object storage.
type Store interface {
	Enabled() bool
	EnsureBucket(ctx context.Context) error
	Put(ctx context.Context, objectKey, contentType string, body []byte) error
	Get(ctx context.Context, objectKey string) ([]byte, string, error)
	GetLimited(ctx context.Context, objectKey string, maxBytes int64) ([]byte, string, error)
	Delete(ctx context.Context, objectKey string) error
}

var (
	storeMu      sync.RWMutex
	defaultStore Store = &noopStore{}
)

// Default returns the process-wide object store.
func Default() Store {
	storeMu.RLock()
	defer storeMu.RUnlock()
	return defaultStore
}

// Status reports configured object-storage health for /health and admin UI.
// Values: "ok", "unavailable", "disabled".
// Prefer Probe for latency/detail; Status is a thin wrapper for callers that
// only need the status string.
func Status() string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, _, _ := Probe(ctx)
	return st
}

// ProbeResult is a live check against the configured S3 endpoint (SeaweedFS).
type ProbeResult struct {
	Status    string // ok | unavailable | disabled
	Detail    string
	LatencyMs int64
	Endpoint  string
	Bucket    string
}

// Probe performs a live HeadBucket against S3_ENDPOINT (SeaweedFS in k3s-dev).
// Unlike Status()'s previous Enabled()-only check, this fails when the
// object store process is down even if the client was initialised at boot.
func Probe(ctx context.Context) (status, detail string, latencyMs int64) {
	cfg := ConfigFromEnv()
	if !cfg.Enabled {
		return "disabled", "", 0
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return "unavailable", "missing S3 credentials", 0
	}

	start := time.Now()
	store, err := NewS3Store(cfg)
	if err != nil {
		return "unavailable", err.Error(), time.Since(start).Milliseconds()
	}
	s3s, ok := store.(*s3Store)
	if !ok {
		return "unavailable", "unexpected store type", time.Since(start).Milliseconds()
	}
	if err := s3s.Ping(ctx); err != nil {
		return "unavailable", err.Error(), time.Since(start).Milliseconds()
	}
	detail = cfg.Endpoint
	if cfg.Bucket != "" {
		detail = cfg.Endpoint + " /" + cfg.Bucket
	}
	return "ok", detail, time.Since(start).Milliseconds()
}

// InitFromEnv configures the default store from environment variables.
func InitFromEnv(ctx context.Context) error {
	cfg := ConfigFromEnv()
	if !cfg.Enabled {
		log.Printf("[storage] S3 disabled (set S3_ENDPOINT to enable SeaweedFS)")
		setDefault(&noopStore{})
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
	setDefault(s)
	log.Printf("[storage] S3 ready endpoint=%s bucket=%s", cfg.Endpoint, cfg.Bucket)
	return nil
}

func setDefault(s Store) {
	storeMu.Lock()
	defaultStore = s
	storeMu.Unlock()
}

// StartReconnectLoop retries InitFromEnv while S3 is configured but not yet
// enabled (e.g. SeaweedFS still starting). Safe to call once at boot.
func StartReconnectLoop(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = 15 * time.Second
	}
	go func() {
		// Immediate attempt so recovery is fast after a brief outage.
		tryReconnect(ctx)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				tryReconnect(ctx)
			}
		}
	}()
}

func tryReconnect(ctx context.Context) {
	cfg := ConfigFromEnv()
	if !cfg.Enabled {
		return
	}
	attemptCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if Default().Enabled() {
		if st, _, _ := Probe(attemptCtx); st == "ok" {
			return
		}
		log.Printf("[storage] live probe failed; resetting client for reconnect")
		setDefault(&noopStore{})
	}
	if err := InitFromEnv(attemptCtx); err != nil {
		log.Printf("[storage] reconnect: %v", err)
	}
}

// SetDefault replaces the default store (tests).
func SetDefault(s Store) {
	setDefault(s)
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

func (n *noopStore) GetLimited(context.Context, string, int64) ([]byte, string, error) {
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
