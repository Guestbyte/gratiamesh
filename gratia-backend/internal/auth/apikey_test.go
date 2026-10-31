package auth

import (
	"testing"

	"gratia/internal/db"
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

func TestAPIKeyCacheInvalidate(t *testing.T) {
	InvalidateAPIKeyCache()
	t.Cleanup(InvalidateAPIKeyCache)
	u := db.GratiaUser{Email: "load@example.com", Enabled: true}
	storeAPIUser("abc", u)
	got, ok := cachedAPIUser("abc")
	if !ok || got.Email != u.Email {
		t.Fatalf("cache miss: %+v %v", got, ok)
	}
	InvalidateAPIKeyCache()
	if _, ok := cachedAPIUser("abc"); ok {
		t.Fatal("cache still populated")
	}
}
