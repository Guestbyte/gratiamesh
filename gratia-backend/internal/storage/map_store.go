package storage

import "context"

// MapStore is an in-memory Store for unit tests.
type MapStore struct {
	objects map[string][]byte
	mimes   map[string]string
}

// NewMapStore returns an empty in-memory object store.
func NewMapStore() *MapStore {
	return &MapStore{
		objects: make(map[string][]byte),
		mimes:   make(map[string]string),
	}
}

func (m *MapStore) Enabled() bool { return true }

func (m *MapStore) EnsureBucket(context.Context) error { return nil }

func (m *MapStore) Put(_ context.Context, key, ct string, body []byte) error {
	m.objects[key] = append([]byte(nil), body...)
	m.mimes[key] = ct
	return nil
}

func (m *MapStore) Get(_ context.Context, key string) ([]byte, string, error) {
	b, ok := m.objects[key]
	if !ok {
		return nil, "", ErrDisabled
	}
	return b, m.mimes[key], nil
}

func (m *MapStore) GetLimited(ctx context.Context, key string, maxBytes int64) ([]byte, string, error) {
	b, ct, err := m.Get(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if maxBytes < 0 || int64(len(b)) > maxBytes {
		return nil, "", ErrObjectTooLarge
	}
	return b, ct, nil
}

func (m *MapStore) Delete(_ context.Context, key string) error {
	delete(m.objects, key)
	delete(m.mimes, key)
	return nil
}
