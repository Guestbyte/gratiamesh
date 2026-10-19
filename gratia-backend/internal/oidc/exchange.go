package oidc

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// TokenResult is the verified identity after code+PKCE exchange.
// AccessClaims is set only when the access token is a JWT that verifies against the issuer JWKS.
type TokenResult struct {
	Claims       Claims
	AccessClaims map[string]any
}

// ExchangeCode swaps the authorization code and verifies the id_token (iss, aud, nonce).
// Token-endpoint failures are not wrapped: oauth2 errors can include the response body.
func ExchangeCode(ctx context.Context, issuer, clientID, clientSecret, redirectURI, code, verifier, nonce string) (TokenResult, error) {
	p, err := ProviderForIssuer(ctx, issuer)
	if err != nil {
		return TokenResult{}, ErrToken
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
		log.Printf("oidc token exchange failed")
		return TokenResult{}, fmt.Errorf("%w: exchange failed", ErrToken)
	}
	rawID, _ := tok.Extra("id_token").(string)
	if strings.TrimSpace(rawID) == "" {
		return TokenResult{}, fmt.Errorf("%w: missing id_token", ErrToken)
	}
	verifierOIDC := p.Verifier(&oidc.Config{ClientID: clientID})
	idTok, err := verifierOIDC.Verify(ctx, rawID)
	if err != nil {
		return TokenResult{}, fmt.Errorf("%w: id_token", ErrToken)
	}
	if nonce != "" && idTok.Nonce != nonce {
		return TokenResult{}, fmt.Errorf("%w: nonce mismatch", ErrToken)
	}
	if idTok.Issuer != "" && trimIssuer(idTok.Issuer) != trimIssuer(issuer) {
		return TokenResult{}, fmt.Errorf("%w: issuer mix-up", ErrToken)
	}
	raw := map[string]any{}
	if err := idTok.Claims(&raw); err != nil {
		return TokenResult{}, fmt.Errorf("%w: claims", ErrToken)
	}
	return TokenResult{
		Claims: Claims{
			Subject: idTok.Subject,
			Issuer:  idTok.Issuer,
			Raw:     raw,
		},
		AccessClaims: verifiedAccessClaims(ctx, p, tok.AccessToken),
	}, nil
}

// verifiedAccessClaims checks a JWT access token with the issuer JWKS.
// SkipClientIDCheck and SkipIssuerCheck keep Entra app-role tokens (aud/iss differ from the id_token).
// Opaque tokens and failed signatures contribute no groups.
func verifiedAccessClaims(ctx context.Context, p *oidc.Provider, accessToken string) map[string]any {
	if p == nil || !jwtLike(accessToken) {
		return nil
	}
	v := p.Verifier(&oidc.Config{SkipClientIDCheck: true, SkipIssuerCheck: true})
	at, err := v.Verify(ctx, accessToken)
	if err != nil {
		return nil
	}
	m := map[string]any{}
	if err := at.Claims(&m); err != nil {
		return nil
	}
	return m
}

func jwtLike(raw string) bool {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	return len(parts) == 3 && parts[0] != "" && parts[1] != "" && parts[2] != ""
}
