package oidc

import (
	"crypto/rand"
	"encoding/base64"

	"golang.org/x/oauth2"
)

// PKCE holds a S256 verifier/challenge pair plus opaque state and nonce.
type PKCE struct {
	Verifier  string
	Challenge string
	State     string
	Nonce     string
}

// NewPKCE generates a fresh Authorization Code + PKCE handshake bundle.
func NewPKCE() (PKCE, error) {
	verifier := oauth2.GenerateVerifier()
	state, err := randomB64(32)
	if err != nil {
		return PKCE{}, err
	}
	nonce, err := randomB64(32)
	if err != nil {
		return PKCE{}, err
	}
	return PKCE{
		Verifier:  verifier,
		Challenge: oauth2.S256ChallengeFromVerifier(verifier),
		State:     state,
		Nonce:     nonce,
	}, nil
}

func randomB64(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
