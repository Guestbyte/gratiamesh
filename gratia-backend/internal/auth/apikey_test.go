package auth

import (
	"testing"
)

func TestGenerateAndHashAPIKey(t *testing.T) {
	plain, hash, err := GenerateUserAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) < 10 || plain[:3] != UserAPIKeyPrefix {
		t.Fatalf("unexpected plain key: %q", plain)
	}
	if hash != HashAPIKey(plain) {
		t.Fatal("hash mismatch")
	}
	if HashAPIKey(plain) != HashAPIKey(plain+" ") {
		t.Fatal("hash should trim whitespace")
	}
}
