package oidc

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type cachedProvider struct {
	p   *oidc.Provider
	exp time.Time
}

var (
	discMu    sync.Mutex
	discCache = map[string]cachedProvider{}
	discTTL   = 10 * time.Minute
)

// ProviderForIssuer returns a cached go-oidc Provider (discovery + JWKS).
// The HTTP client pins DNS and refuses link-local and cloud-metadata targets.
func ProviderForIssuer(ctx context.Context, issuer string) (*oidc.Provider, error) {
	issuer = trimIssuer(issuer)
	if err := ValidateIssuerURL(issuer); err != nil {
		return nil, err
	}
	now := time.Now()
	discMu.Lock()
	if c, ok := discCache[issuer]; ok && now.Before(c.exp) {
		p := c.p
		discMu.Unlock()
		return p, nil
	}
	discMu.Unlock()

	ctx = oidc.ClientContext(ctx, discoveryHTTP)
	p, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		host := issuer
		if u, perr := url.Parse(issuer); perr == nil && u.Host != "" {
			host = u.Host
		}
		log.Printf("oidc discovery failed host=%s", host)
		return nil, fmt.Errorf("%w: discovery failed", ErrToken)
	}
	discMu.Lock()
	discCache[issuer] = cachedProvider{p: p, exp: now.Add(discTTL)}
	discMu.Unlock()
	return p, nil
}

// TestDiscovery hits the issuer well-known document (admin Test button).
func TestDiscovery(ctx context.Context, issuer string) (map[string]any, error) {
	issuer = trimIssuer(issuer)
	if err := ValidateIssuerURL(issuer); err != nil {
		return nil, err
	}
	p, err := ProviderForIssuer(ctx, issuer)
	if err != nil {
		return nil, ErrToken
	}
	var claims map[string]any
	if err := p.Claims(&claims); err != nil {
		return nil, ErrToken
	}
	out := map[string]any{
		"issuer":                 claims["issuer"],
		"authorization_endpoint": claims["authorization_endpoint"],
		"token_endpoint":         claims["token_endpoint"],
		"jwks_uri":               claims["jwks_uri"],
		"userinfo_endpoint":      claims["userinfo_endpoint"],
		"end_session_endpoint":   claims["end_session_endpoint"],
		"ok":                     true,
	}
	return out, nil
}

// AuthCodeURL builds the IdP authorize redirect (PKCE S256).
func AuthCodeURL(p *oidc.Provider, clientID, redirectURI, scopes, state, nonce, challenge string, promptNone bool) string {
	cfg := oauth2.Config{
		ClientID:    clientID,
		RedirectURL: redirectURI,
		Endpoint:    p.Endpoint(),
		Scopes:      splitScopes(scopes),
	}
	opts := []oauth2.AuthCodeOption{
		oauth2.SetAuthURLParam("code_challenge", challenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
		oidc.Nonce(nonce),
	}
	if promptNone {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "none"))
	}
	return cfg.AuthCodeURL(state, opts...)
}

func splitScopes(s string) []string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return []string{oidc.ScopeOpenID, "email", "profile"}
	}
	hasOpenID := false
	for _, f := range fields {
		if f == oidc.ScopeOpenID {
			hasOpenID = true
			break
		}
	}
	if !hasOpenID {
		fields = append([]string{oidc.ScopeOpenID}, fields...)
	}
	return fields
}

func trimIssuer(s string) string {
	return strings.TrimRight(s, "/")
}
