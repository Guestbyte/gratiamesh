package websearch

import (
	"context"
	"encoding/json"
	"testing"
)

func TestPrepareStoreSealsKey(t *testing.T) {
	t.Setenv("JWT_SECRET", "websearch-test-jwt-secret")
	raw, err := PrepareStore(json.RawMessage(`{"provider":"tavily","api_key":"secret-key","daily_cap":10}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKeyEnc == "" || cfg.APIKeyEnc == "secret-key" {
		t.Fatalf("expected sealed key, got %q", cfg.APIKeyEnc)
	}
	plain, err := cfg.OpenAPIKey(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if plain != "secret-key" {
		t.Fatalf("unseal = %q", plain)
	}
	pub := cfg.Public(3)
	if !pub.HasAPIKey || pub.UsedToday != 3 || pub.Provider != "tavily" {
		t.Fatalf("public = %#v", pub)
	}
	b, _ := json.Marshal(pub)
	if string(b) == "" || contains(string(b), "secret-key") || contains(string(b), "api_key_enc") {
		t.Fatalf("public leaked secret: %s", b)
	}
}

func TestPrepareStoreKeepsExistingKey(t *testing.T) {
	t.Setenv("JWT_SECRET", "websearch-test-jwt-secret")
	first, err := PrepareStore(json.RawMessage(`{"provider":"brave","api_key":"k1"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := PrepareStore(json.RawMessage(`{"provider":"brave","daily_cap":50}`), first)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := ParseConfig(second)
	if cfg.DailyCap != 50 {
		t.Fatalf("cap=%d", cfg.DailyCap)
	}
	plain, err := cfg.OpenAPIKey(context.Background())
	if err != nil || plain != "k1" {
		t.Fatalf("key=%q err=%v", plain, err)
	}
}

func contains(s, sub string) bool {
	return len(sub) > 0 && (s == sub || len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})())
}
