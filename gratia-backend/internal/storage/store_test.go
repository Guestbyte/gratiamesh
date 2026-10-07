package storage

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSanitizeFilename(t *testing.T) {
	assert.Equal(t, "report.pdf", sanitizeFilename("../../report.pdf"))
	assert.Equal(t, "file", sanitizeFilename(""))
}

func TestKey(t *testing.T) {
	k := Key(PrefixKnowledge, "550e8400-e29b-41d4-a716-446655440000", "My Doc.pdf")
	assert.Contains(t, k, "knowledge/")
	assert.Contains(t, k, "My_Doc.pdf")
}

func TestNoopStoreDisabled(t *testing.T) {
	var s Store = &noopStore{}
	assert.False(t, s.Enabled())
	err := s.Put(context.Background(), "x", "text/plain", []byte("a"))
	assert.ErrorIs(t, err, ErrDisabled)
}

type memStore struct {
	objects map[string][]byte
	mimes   map[string]string
}

func (m *memStore) Enabled() bool { return true }

func (m *memStore) EnsureBucket(context.Context) error { return nil }

func (m *memStore) Put(_ context.Context, key, ct string, body []byte) error {
	if m.objects == nil {
		m.objects = map[string][]byte{}
		m.mimes = map[string]string{}
	}
	m.objects[key] = append([]byte(nil), body...)
	m.mimes[key] = ct
	return nil
}

func (m *memStore) Get(_ context.Context, key string) ([]byte, string, error) {
	b, ok := m.objects[key]
	if !ok {
		return nil, "", ErrDisabled
	}
	return b, m.mimes[key], nil
}

func (m *memStore) GetLimited(ctx context.Context, key string, maxBytes int64) ([]byte, string, error) {
	b, ct, err := m.Get(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if maxBytes < 0 || int64(len(b)) > maxBytes {
		return nil, "", ErrObjectTooLarge
	}
	return b, ct, nil
}

func (m *memStore) Delete(_ context.Context, key string) error {
	delete(m.objects, key)
	delete(m.mimes, key)
	return nil
}

func TestMemStoreRoundTrip(t *testing.T) {
	m := &memStore{}
	key := Key(PrefixBranding, "system", "logo.png")
	require.NoError(t, m.Put(context.Background(), key, "image/png", []byte{0x89, 'P'}))
	data, ct, err := m.Get(context.Background(), key)
	require.NoError(t, err)
	assert.Equal(t, "image/png", ct)
	assert.Equal(t, []byte{0x89, 'P'}, data)
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "http://localhost:8333")
	t.Setenv("S3_ACCESS_KEY", "gratia")
	t.Setenv("S3_SECRET_KEY", "secret")
	cfg := ConfigFromEnv()
	assert.True(t, cfg.Enabled)
	assert.Equal(t, "gratia", cfg.Bucket)
}
