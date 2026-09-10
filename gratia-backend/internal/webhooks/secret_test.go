package webhooks

import (
	"os"
	"testing"
)

func TestGenerateEncryptDecrypt(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-jwt-secret-at-least-32-characters-long!!")
	_ = os.Unsetenv("WEBHOOK_SECRET_KEY")

	gen, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	if !stringsHasPrefix(gen.Plain, SecretPrefix) {
		t.Fatalf("prefix: %q", gen.Plain)
	}
	if gen.Hash == "" || len(gen.Enc) == 0 {
		t.Fatal("missing hash or enc")
	}
	plain, err := DecryptSecret(gen.Enc)
	if err != nil {
		t.Fatal(err)
	}
	if plain != gen.Plain {
		t.Fatalf("roundtrip mismatch")
	}
	if HashSecret(plain) != gen.Hash {
		t.Fatal("hash mismatch")
	}
}

func stringsHasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}
