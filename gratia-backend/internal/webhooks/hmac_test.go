package webhooks

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestSignVerifyRoundtrip(t *testing.T) {
	secret := "whsec_testsecret_abcdefghijklmnopqrstuvwxyz"
	body := []byte(`{"event":"ping"}`)
	ts := time.Now().Unix()
	sig := SignBody(body, secret)
	h := http.Header{}
	h.Set(HeaderSignature, sig)
	h.Set(HeaderTimestamp, strconv.FormatInt(ts, 10))
	res := Verify(h, body, secret, time.Now(), DefaultSkew)
	if !res.OK {
		t.Fatalf("expected OK, got %q", res.Reason)
	}
}

func TestVerifyRejectsBadSignature(t *testing.T) {
	secret := "whsec_testsecret_abcdefghijklmnopqrstuvwxyz"
	body := []byte(`{"event":"ping"}`)
	h := http.Header{}
	h.Set(HeaderSignature, "sha256=deadbeef")
	h.Set(HeaderTimestamp, strconv.FormatInt(time.Now().Unix(), 10))
	res := Verify(h, body, secret, time.Now(), DefaultSkew)
	if res.OK {
		t.Fatal("expected rejection")
	}
}

func TestVerifyRejectsReplay(t *testing.T) {
	secret := "whsec_testsecret_abcdefghijklmnopqrstuvwxyz"
	body := []byte(`payload`)
	old := time.Now().Add(-10 * time.Minute).Unix()
	sig := SignBody(body, secret)
	h := http.Header{}
	h.Set(HeaderSignature, sig)
	h.Set(HeaderTimestamp, strconv.FormatInt(old, 10))
	res := Verify(h, body, secret, time.Now(), DefaultSkew)
	if res.OK {
		t.Fatal("expected replay rejection")
	}
	if res.Reason == "" {
		t.Fatal("expected reason")
	}
}

func TestIdempotencyKeyFallback(t *testing.T) {
	h := http.Header{}
	k := IdempotencyKeyFrom(h, []byte("abc"), 123)
	if k == "" || len(k) != 64 {
		t.Fatalf("unexpected key %q", k)
	}
	h.Set(HeaderIdempotencyKey, "my-key")
	if IdempotencyKeyFrom(h, []byte("abc"), 123) != "my-key" {
		t.Fatal("header key not used")
	}
}
