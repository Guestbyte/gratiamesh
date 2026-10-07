package handlers

import (
	"context"
	"testing"

	"gratia/internal/storage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDetectImageMIMEPNG(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	mime, err := detectImageMIME(png)
	require.NoError(t, err)
	assert.Equal(t, "image/png", mime)
}

func TestBrandingObjectStoreRoundTrip(t *testing.T) {
	mem := &memStoreHarness{objects: map[string][]byte{}, mimes: map[string]string{}}
	storage.SetDefault(mem)

	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	key := storage.Key(storage.PrefixBranding, "system", "logo.png")
	require.NoError(t, mem.Put(context.Background(), key, "image/png", png))
	got, ct, err := mem.Get(context.Background(), key)
	require.NoError(t, err)
	assert.Equal(t, "image/png", ct)
	assert.Equal(t, png, got)
}

type memStoreHarness struct {
	objects map[string][]byte
	mimes   map[string]string
}

func (m *memStoreHarness) Enabled() bool { return true }

func (m *memStoreHarness) EnsureBucket(context.Context) error { return nil }

func (m *memStoreHarness) Put(_ context.Context, key, ct string, body []byte) error {
	if m.objects == nil {
		m.objects = map[string][]byte{}
		m.mimes = map[string]string{}
	}
	m.objects[key] = append([]byte(nil), body...)
	m.mimes[key] = ct
	return nil
}

func (m *memStoreHarness) Get(_ context.Context, key string) ([]byte, string, error) {
	b, ok := m.objects[key]
	if !ok {
		return nil, "", storage.ErrDisabled
	}
	return b, m.mimes[key], nil
}

func (m *memStoreHarness) GetLimited(ctx context.Context, key string, maxBytes int64) ([]byte, string, error) {
	b, ct, err := m.Get(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if maxBytes < 0 || int64(len(b)) > maxBytes {
		return nil, "", storage.ErrObjectTooLarge
	}
	return b, ct, nil
}

func (m *memStoreHarness) Delete(_ context.Context, key string) error {
	delete(m.objects, key)
	return nil
}
