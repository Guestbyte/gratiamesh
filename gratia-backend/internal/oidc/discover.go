package oidc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Metadata is the slice of discovery this login flow needs.
type Metadata struct {
	Issuer   string
	AuthURL  string
	TokenURL string
	JWKSURL  string
}

// NormalizeIssuer strips space and a trailing slash so stored issuers match tokens.
func NormalizeIssuer(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

// ValidateIssuer accepts https issuers, and http only for localhost.
func ValidateIssuer(raw string) error {
	iss := NormalizeIssuer(raw)
	u, err := url.Parse(iss)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
		return fmt.Errorf("issuer must be an absolute URL")
	}
	if u.Scheme == "https" {
		return nil
	}
	host := u.Hostname()
	if u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1") {
		return nil
	}
	return fmt.Errorf("issuer must use https")
}

// Discover loads the OpenID provider document for issuer.
func Discover(ctx context.Context, client *http.Client, issuer string) (Metadata, error) {
	if err := ValidateIssuer(issuer); err != nil {
		return Metadata{}, err
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	endpoint := NormalizeIssuer(issuer) + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Metadata{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return Metadata{}, fmt.Errorf("oidc: discover: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Metadata{}, err
	}
	if res.StatusCode != http.StatusOK {
		return Metadata{}, fmt.Errorf("oidc: discover status %d", res.StatusCode)
	}
	var doc struct {
		Issuer                string `json:"issuer"`
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		JWKSURI               string `json:"jwks_uri"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return Metadata{}, fmt.Errorf("oidc: discover json: %w", err)
	}
	if NormalizeIssuer(doc.Issuer) != NormalizeIssuer(issuer) {
		return Metadata{}, fmt.Errorf("oidc: discovery issuer does not match")
	}
	if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.JWKSURI == "" {
		return Metadata{}, fmt.Errorf("oidc: discovery document is incomplete")
	}
	return Metadata{
		Issuer:   NormalizeIssuer(doc.Issuer),
		AuthURL:  doc.AuthorizationEndpoint,
		TokenURL: doc.TokenEndpoint,
		JWKSURL:  doc.JWKSURI,
	}, nil
}
