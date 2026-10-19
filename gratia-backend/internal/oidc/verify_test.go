package oidc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestEmailDomainAndNextPath(t *testing.T) {
	if !EmailDomainAllowed("Ana@Example.com", []string{"example.com"}) {
		t.Fatal("domain should match")
	}
	if EmailDomainAllowed("ana@evil.com", []string{"example.com"}) {
		t.Fatal("other domain")
	}
	if EmailDomainAllowed("not-an-email", []string{"example.com"}) {
		t.Fatal("missing at")
	}
	if got := SafeNextPath("https://evil.example/v2/"); got != "/v2/" {
		t.Fatalf("open redirect: %s", got)
	}
	if got := SafeNextPath("/app/chat?x=1"); got != "/app/chat?x=1" {
		t.Fatalf("app path: %s", got)
	}
	if got := SafeNextPath("//evil"); got != "/v2/" {
		t.Fatalf("scheme-relative: %s", got)
	}
}

func TestVerifyIDToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	kid := "test-key"
	jwks := map[string]any{
		"keys": []map[string]string{{
			"kty": "RSA",
			"use": "sig",
			"alg": "RS256",
			"kid": kid,
			"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}},
	}
	mux := http.NewServeMux()
	var issuer string
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer":                 issuer,
			"authorization_endpoint": issuer + "/auth",
			"token_endpoint":         issuer + "/token",
			"jwks_uri":               issuer + "/jwks",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jwks)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	issuer = srv.URL

	meta, err := Discover(context.Background(), srv.Client(), issuer)
	if err != nil {
		t.Fatal(err)
	}
	if meta.JWKSURL != issuer+"/jwks" {
		t.Fatalf("jwks url %s", meta.JWKSURL)
	}

	nonce := "nonce-1"
	claims := jwt.MapClaims{
		"iss":            issuer,
		"sub":            "user-1",
		"aud":            "client-1",
		"exp":            time.Now().Add(time.Hour).Unix(),
		"iat":            time.Now().Unix(),
		"nonce":          nonce,
		"email":          "ana@example.com",
		"email_verified": true,
		"name":           "Ana",
		"groups":         []string{"ops"},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	id, err := VerifyIDToken(context.Background(), srv.Client(), raw, issuer, "client-1", nonce, meta.JWKSURL)
	if err != nil {
		t.Fatal(err)
	}
	if id.Subject != "user-1" {
		t.Fatalf("sub %s", id.Subject)
	}
	if !BoolClaim(id.Claims, "email_verified") {
		t.Fatal("email not verified")
	}
	if got := StringListClaim(id.Claims, "groups"); len(got) != 1 || got[0] != "ops" {
		t.Fatalf("groups %#v", got)
	}

	if _, err := VerifyIDToken(context.Background(), srv.Client(), raw, issuer, "client-1", "other", meta.JWKSURL); err == nil {
		t.Fatal("bad nonce should fail")
	}
	if _, err := VerifyIDToken(context.Background(), srv.Client(), raw, issuer, "other-client", nonce, meta.JWKSURL); err == nil {
		t.Fatal("bad audience should fail")
	}
}

func TestNewPKCE(t *testing.T) {
	a, err := NewPKCE()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewPKCE()
	if err != nil {
		t.Fatal(err)
	}
	if a.Verifier == "" || a.Challenge == "" || a.State == "" || a.Nonce == "" {
		t.Fatal("empty pkce")
	}
	if a.State == b.State || a.Challenge == a.Verifier {
		t.Fatal("pkce not unique")
	}
}
