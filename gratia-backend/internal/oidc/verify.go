package oidc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
)

// Identity is a verified ID token. Claims keeps the raw payload for email and groups.
type Identity struct {
	Issuer  string
	Subject string
	Nonce   string
	Claims  map[string]any
}

// VerifyIDToken checks signature, issuer, audience, expiry, and nonce against a JWKS URL.
func VerifyIDToken(ctx context.Context, client *http.Client, raw, issuer, audience, nonce, jwksURL string) (Identity, error) {
	if raw == "" {
		return Identity{}, fmt.Errorf("oidc: empty id token")
	}
	keys, err := fetchJWKS(ctx, client, jwksURL)
	if err != nil {
		return Identity{}, err
	}
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256", "RS384", "RS512", "ES256", "ES384"}),
		jwt.WithIssuer(NormalizeIssuer(issuer)),
		jwt.WithAudience(audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(60*time.Second),
	)
	claims := jwt.MapClaims{}
	token, err := parser.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		kid, _ := token.Header["kid"].(string)
		key, ok := keys[kid]
		if !ok && kid == "" && len(keys) == 1 {
			for _, only := range keys {
				return only, nil
			}
		}
		if !ok {
			return nil, fmt.Errorf("oidc: unknown signing key")
		}
		return key, nil
	})
	if err != nil || !token.Valid {
		return Identity{}, fmt.Errorf("oidc: id token: %w", err)
	}
	gotNonce, _ := claims["nonce"].(string)
	if nonce == "" || gotNonce != nonce {
		return Identity{}, fmt.Errorf("oidc: nonce mismatch")
	}
	sub, _ := claims["sub"].(string)
	if sub == "" {
		return Identity{}, fmt.Errorf("oidc: id token has no subject")
	}
	copied := make(map[string]any, len(claims))
	for k, v := range claims {
		copied[k] = v
	}
	return Identity{Issuer: NormalizeIssuer(issuer), Subject: sub, Nonce: gotNonce, Claims: copied}, nil
}

// ExchangeCode trades an authorization code for an ID token.
func ExchangeCode(ctx context.Context, client *http.Client, meta Metadata, clientID, clientSecret, code, verifier, redirectURI string) (string, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, client)
	conf := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint: oauth2.Endpoint{
			AuthURL:  meta.AuthURL,
			TokenURL: meta.TokenURL,
		},
		RedirectURL: redirectURI,
		Scopes:      []string{"openid"},
	}
	tok, err := conf.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", fmt.Errorf("oidc: token exchange: %w", err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return "", fmt.Errorf("oidc: token response has no id_token")
	}
	return raw, nil
}

func fetchJWKS(ctx context.Context, client *http.Client, jwksURL string) (map[string]any, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("oidc: jwks: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oidc: jwks status %d", res.StatusCode)
	}
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("oidc: jwks json: %w", err)
	}
	out := make(map[string]any, len(doc.Keys))
	for _, key := range doc.Keys {
		if key.Use != "" && key.Use != "sig" {
			continue
		}
		pub, err := key.public()
		if err != nil {
			continue
		}
		out[key.Kid] = pub
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("oidc: jwks has no signing keys")
	}
	return out, nil
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func (k jwk) public() (any, error) {
	switch k.Kty {
	case "RSA":
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, err
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, err
		}
		e := 0
		for _, b := range eb {
			e = e<<8 | int(b)
		}
		if e == 0 {
			return nil, fmt.Errorf("oidc: rsa exponent")
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}, nil
	case "EC":
		if k.Crv != "P-256" {
			return nil, fmt.Errorf("oidc: unsupported curve %s", k.Crv)
		}
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, err
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, err
		}
		return &ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(xb),
			Y:     new(big.Int).SetBytes(yb),
		}, nil
	default:
		return nil, fmt.Errorf("oidc: unsupported key type %s", k.Kty)
	}
}
