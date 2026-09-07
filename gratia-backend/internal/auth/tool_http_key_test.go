package auth

import (
	"testing"
	"time"
)

func TestGenerateToolHTTPKey(t *testing.T) {
	plain, prefix, hash, err := GenerateToolHTTPKey()
	if err != nil {
		t.Fatal(err)
	}
	if plain[:3] != ToolHTTPKeyPrefix {
		t.Fatalf("prefix: %s", plain)
	}
	if !stringsHasPrefix(prefix, ToolHTTPKeyPrefix) {
		t.Fatalf("visible prefix: %s", prefix)
	}
	if hash != HashAPIKey(plain) {
		t.Fatal("hash mismatch")
	}
	if HashAPIKey(plain) == HashAPIKey(plain+"x") {
		t.Fatal("hash collision")
	}
}

func TestOptionalExpiresAt(t *testing.T) {
	if OptionalExpiresAt(nil).Valid {
		t.Fatal("nil should be invalid")
	}
	now := time.Now()
	got := OptionalExpiresAt(&now)
	if !got.Valid {
		t.Fatal("expected valid")
	}
}

func stringsHasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}
