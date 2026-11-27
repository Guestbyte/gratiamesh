package vaultwse3_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"gratia/internal/secretskek"
	"gratia/internal/vaultwse3"

	"github.com/google/uuid"
)

func TestSealOpenRoundTrip(t *testing.T) {
	dir := t.TempDir()
	id := "local-test"
	if _, err := secretskek.GenerateLocalKey(dir, id); err != nil {
		t.Fatal(err)
	}
	t.Setenv(secretskek.EnvKEKDir, dir)
	t.Setenv(secretskek.EnvKEKCurrentID, id)
	if _, err := secretskek.LoadFromEnv(); err != nil {
		t.Fatal(err)
	}

	sid := uuid.New()
	plain := []byte("sk-test-secret-value")
	ct, nonce, wrapped, keyID, err := vaultwse3.Seal(context.Background(), sid, 1, "bearer", plain)
	if err != nil {
		t.Fatal(err)
	}
	if keyID != id {
		t.Fatalf("keyID=%q", keyID)
	}
	got, err := vaultwse3.Open(context.Background(), sid, 1, "bearer", ct, nonce, wrapped, keyID)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(plain) {
		t.Fatalf("got %q", got)
	}
	// AAD mismatch must fail.
	if _, err := vaultwse3.Open(context.Background(), sid, 2, "bearer", ct, nonce, wrapped, keyID); err == nil {
		t.Fatal("expected AAD failure on version swap")
	}
	if _, err := vaultwse3.Open(context.Background(), uuid.New(), 1, "bearer", ct, nonce, wrapped, keyID); err == nil {
		t.Fatal("expected AAD failure on secret id swap")
	}
	_ = filepath.Join(dir, id)
	_ = os.Getenv(secretskek.EnvKEKDir)
}
