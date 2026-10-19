package oidc

import (
	"context"
	"fmt"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// TokenResult is the verified identity after code+PKCE exchange.
type TokenResult struct {
	Claims      Claims
	AccessToken string
}

// ExchangeCode swaps the authorization code, verifies the id_token (iss, aud, nonce).
func ExchangeCode(ctx context.Context, issuer, clientID, clientSecret, redirectURI, code, verifier, nonce string) (TokenResult, error) {
	p, err := ProviderForIssuer(ctx, issuer)
	if err != nil {
		return TokenResult{}, fmt.Errorf("%w: %v", ErrToken, err)
	}
	cfg := oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURI,
		Endpoint:     p.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID},
	}
	ctx = oidc.ClientContext(ctx, discoveryHTTP)
	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return TokenResult{}, fmt.Errorf("%w: exchange: %v", ErrToken, err)
	}
	rawID, _ := tok.Extra("id_token").(string)
	if strings.TrimSpace(rawID) == "" {
		return TokenResult{}, fmt.Errorf("%w: missing id_token", ErrToken)
	}
	verifierOIDC := p.Verifier(&oidc.Config{ClientID: clientID})
	idTok, err := verifierOIDC.Verify(ctx, rawID)
	if err != nil {
		return TokenResult{}, fmt.Errorf("%w: id_token: %v", ErrToken, err)
	}
	if nonce != "" && idTok.Nonce != nonce {
		return TokenResult{}, fmt.Errorf("%w: nonce mismatch", ErrToken)
	}
	if idTok.Issuer != "" && trimIssuer(idTok.Issuer) != trimIssuer(issuer) {
		return TokenResult{}, fmt.Errorf("%w: issuer mix-up", ErrToken)
	}
	raw := map[string]any{}
	if err := idTok.Claims(&raw); err != nil {
		return TokenResult{}, fmt.Errorf("%w: claims: %v", ErrToken, err)
	}
	return TokenResult{
		Claims: Claims{
			Subject: idTok.Subject,
			Issuer:  idTok.Issuer,
			Raw:     raw,
		},
		AccessToken: tok.AccessToken,
	}, nil
}
