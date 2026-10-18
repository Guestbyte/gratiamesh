package storage

import (
	"context"
	"errors"
	"testing"
)

func TestMapStoreGetLimitedRejectsOversizedObject(t *testing.T) {
	store := NewMapStore()
	if err := store.Put(context.Background(), "bundle", "application/octet-stream", []byte("123456")); err != nil {
		t.Fatal(err)
	}

	data, _, err := store.GetLimited(context.Background(), "bundle", 5)
	if !errors.Is(err, ErrObjectTooLarge) {
		t.Fatalf("expected ErrObjectTooLarge, got %v", err)
	}
	if data != nil {
		t.Fatalf("oversized object returned %d bytes", len(data))
	}
}
