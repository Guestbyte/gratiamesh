package handlers

import (
	"net/http"
	"testing"
)

func TestToolHTTPIdempotencyKey(t *testing.T) {
	h := http.Header{}
	if got := toolHTTPIdempotencyKey(h); got != "" {
		t.Fatalf("empty headers → %q", got)
	}
	h.Set("X-Gratia-Idempotency-Key", "legacy-key")
	if got := toolHTTPIdempotencyKey(h); got != "legacy-key" {
		t.Fatalf("gratia header → %q", got)
	}
	h.Set("Idempotency-Key", "std-key")
	if got := toolHTTPIdempotencyKey(h); got != "std-key" {
		t.Fatalf("standard header wins → %q", got)
	}
}

func TestToolHTTPRequestHashStable(t *testing.T) {
	a := toolHTTPRequestHash([]byte(`{"a":1}`))
	b := toolHTTPRequestHash([]byte(`{"a":1}`))
	c := toolHTTPRequestHash([]byte(`{"a":2}`))
	if a != b {
		t.Fatalf("same body hashes differ: %s vs %s", a, b)
	}
	if a == c {
		t.Fatal("different bodies should hash differently")
	}
	if len(a) != 64 {
		t.Fatalf("expected sha256 hex len 64, got %d", len(a))
	}
}
