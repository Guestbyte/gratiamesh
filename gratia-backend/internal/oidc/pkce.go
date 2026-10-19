package oidc

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// PKCE is a one-time login challenge. The verifier stays on the server;
// the IdP only sees the S256 challenge.
type PKCE struct {
	Verifier  string
	Challenge string
	State     string
	Nonce     string
}

// NewPKCE builds a fresh S256 challenge plus state and nonce.
func NewPKCE() (PKCE, error) {
	verifier, err := randomToken(32)
	if err != nil {
		return PKCE{}, err
	}
	state, err := randomToken(32)
	if err != nil {
		return PKCE{}, err
	}
	nonce, err := randomToken(32)
	if err != nil {
		return PKCE{}, err
	}
	sum := sha256.Sum256([]byte(verifier))
	return PKCE{
		Verifier:  verifier,
		Challenge: base64.RawURLEncoding.EncodeToString(sum[:]),
		State:     state,
		Nonce:     nonce,
	}, nil
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("oidc: random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
