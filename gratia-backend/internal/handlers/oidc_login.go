package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	gratiamiddleware "gratia/internal/middleware"
	oidcauth "gratia/internal/oidc"
	"gratia/internal/rbac"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

const (
	oidcStateCookie = "gratia_oidc_state"
	oidcHintCookie  = "gratia_oidc_hint"
	oidcStateTTL    = 10 * time.Minute
	oidcHintTTL     = 90 * 24 * time.Hour
)

type publicOIDCProvider struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	DisplayName  string    `json:"display_name"`
	IsDefault    bool      `json:"is_default"`
	SortOrder    int32     `json:"sort_order"`
	EmailDomains []string  `json:"email_domains"`
}

// ListPublicOIDCProviders is GET /api/v1/auth/oidc/providers (unauthenticated).
func ListPublicOIDCProviders(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !oidcauth.SSOEnabled() {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]publicOIDCProvider{})
			return
		}
		rows, err := queries.ListEnabledOIDCProviders(r.Context())
		if err != nil {
			httpx.WriteInternalError(w, "handlers/oidc", err)
			return
		}
		out := make([]publicOIDCProvider, 0, len(rows))
		for _, p := range rows {
			out = append(out, publicOIDCProvider{
				ID: p.ID, Name: p.Name, DisplayName: p.DisplayName,
				IsDefault: p.IsDefault, SortOrder: p.SortOrder, EmailDomains: p.EmailDomains,
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}
}

// StartOIDC is GET /api/v1/auth/oidc/start?provider=&next=&prompt=none
func StartOIDC(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		audit := gratiamiddleware.LoginAuditFromContext(r.Context())
		if !oidcauth.SSOEnabled() {
			if audit != nil {
				audit.Outcome = "oidc_disabled"
			}
			http.Redirect(w, r, oidcauth.LoginErrorURL(r.URL.Query().Get("next"), "oidc_disabled"), http.StatusFound)
			return
		}
		_ = queries.ReapOIDCAuthStates(r.Context())
		promptNone := r.URL.Query().Get("prompt") == "none"
		if len(r.URL.Query().Get("provider")) > 128 {
			http.Redirect(w, r, oidcauth.LoginErrorURL("/admin/", "provider_disabled"), http.StatusFound)
			return
		}
		rawNext := r.URL.Query().Get("next")
		if len(rawNext) > 512 {
			rawNext = ""
		}
		next := oidcauth.SafeNext(rawNext, "/admin/")
		p, err := resolveOIDCProvider(r.Context(), queries, r.URL.Query().Get("provider"))
		if err != nil || !p.Enabled {
			if audit != nil {
				audit.Outcome = "oidc_provider"
			}
			http.Redirect(w, r, oidcauth.LoginErrorURL(next, "provider_disabled"), http.StatusFound)
			return
		}
		pkce, err := oidcauth.NewPKCE()
		if err != nil {
			httpx.WriteInternalError(w, "handlers/oidc", err)
			return
		}
		if err := queries.InsertOIDCAuthState(r.Context(), db.InsertOIDCAuthStateParams{
			State:         pkce.State,
			ProviderID:    p.ID,
			Nonce:         pkce.Nonce,
			CodeVerifier:  pkce.Verifier,
			RedirectAfter: next,
			PromptNone:    promptNone,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/oidc", err)
			return
		}
		setOIDCStateCookie(w, r, pkce.State)
		idp, err := oidcauth.ProviderForIssuer(r.Context(), p.Issuer)
		if err != nil {
			log.Printf("oidc discovery failed provider_id=%s", p.ID)
			if audit != nil {
				audit.Outcome = "oidc_discovery"
			}
			http.Redirect(w, r, oidcauth.LoginErrorURL(next, "token"), http.StatusFound)
			return
		}
		authURL, err := oidcauth.SafeAuthorizeURL(oidcauth.AuthCodeURL(idp, p.ClientID, oidcauth.CanonicalRedirectURI(), p.Scopes, pkce.State, pkce.Nonce, pkce.Challenge, promptNone))
		if err != nil {
			log.Printf("oidc authorize url rejected provider_id=%s", p.ID)
			if audit != nil {
				audit.Outcome = "oidc_discovery"
			}
			http.Redirect(w, r, oidcauth.LoginErrorURL(next, "token"), http.StatusFound)
			return
		}
		if audit != nil {
			audit.Outcome = "oidc_start"
		}
		http.Redirect(w, r, authURL, http.StatusFound)
	}
}

// ResumeOIDC reads the HttpOnly hint cookie and starts silent SSO, or bounces to login.
func ResumeOIDC(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next := oidcauth.SafeNext(r.URL.Query().Get("next"), "/admin/")
		c, err := r.Cookie(oidcHintCookie)
		if err != nil || strings.TrimSpace(c.Value) == "" || !oidcauth.SSOEnabled() {
			page := "/admin/login?oidc_skip=1"
			if strings.HasPrefix(next, "/app") {
				page = "/app/login?oidc_skip=1"
			}
			http.Redirect(w, r, page, http.StatusFound)
			return
		}
		q := r.URL.Query()
		q.Set("provider", c.Value)
		q.Set("prompt", "none")
		q.Set("next", next)
		r.URL.RawQuery = q.Encode()
		StartOIDC(queries).ServeHTTP(w, r)
	}
}

// ClearOIDCHint clears the last-IdP hint (force_login / use another account).
func ClearOIDCHint() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		clearCookie(w, r, oidcHintCookie, "/")
		w.WriteHeader(http.StatusNoContent)
	}
}

// CallbackOIDC is GET /api/v1/auth/oidc/callback.
func CallbackOIDC(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		audit := gratiamiddleware.LoginAuditFromContext(r.Context())
		_ = queries.ReapOIDCAuthStates(r.Context())
		q := r.URL.Query()
		if idpErr := q.Get("error"); idpErr != "" {
			state := q.Get("state")
			promptNone := false
			if st, err := queries.GetOIDCAuthState(r.Context(), state); err == nil {
				promptNone = st.PromptNone
				_ = queries.DeleteOIDCAuthState(r.Context(), state)
				if promptNone && (idpErr == "login_required" || idpErr == "interaction_required" || idpErr == "consent_required") {
					if audit != nil {
						audit.Outcome = "oidc_silent_failed"
					}
					http.Redirect(w, r, oidcauth.LoginErrorURL(st.RedirectAfter, "sso_silent_failed"), http.StatusFound)
					return
				}
				code := "denied"
				if idpErr != "access_denied" {
					code = "token"
				}
				if audit != nil {
					audit.Outcome = "oidc_" + code
				}
				http.Redirect(w, r, oidcauth.LoginErrorURL(st.RedirectAfter, code), http.StatusFound)
				return
			}
			if audit != nil {
				audit.Outcome = "oidc_denied"
			}
			http.Redirect(w, r, oidcauth.LoginErrorURL("/admin/", "denied"), http.StatusFound)
			return
		}

		state := q.Get("state")
		code := q.Get("code")
		if len(state) > 512 || len(code) > 2048 || state == "" || code == "" {
			if audit != nil {
				audit.Outcome = "oidc_state"
			}
			http.Redirect(w, r, oidcauth.LoginErrorURL("/admin/", "state"), http.StatusFound)
			return
		}
		cookie, _ := r.Cookie(oidcStateCookie)
		if cookie == nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
			_ = queries.DeleteOIDCAuthState(r.Context(), state)
			if audit != nil {
				audit.Outcome = "oidc_state"
			}
			http.Redirect(w, r, oidcauth.LoginErrorURL("/admin/", "state"), http.StatusFound)
			return
		}
		st, err := queries.GetOIDCAuthState(r.Context(), state)
		_ = queries.DeleteOIDCAuthState(r.Context(), state)
		clearCookie(w, r, oidcStateCookie, "/api/v1/auth/oidc")
		if err != nil {
			if audit != nil {
				audit.Outcome = "oidc_state"
			}
			http.Redirect(w, r, oidcauth.LoginErrorURL("/admin/", "state"), http.StatusFound)
			return
		}
		provider, err := queries.GetOIDCProvider(r.Context(), st.ProviderID)
		if err != nil || !provider.Enabled {
			http.Redirect(w, r, oidcauth.LoginErrorURL(st.RedirectAfter, "provider_disabled"), http.StatusFound)
			return
		}
		secret := ""
		if len(provider.ClientSecretEnc) > 0 {
			secret, err = webhooks.DecryptSecret(provider.ClientSecretEnc)
			if err != nil {
				log.Printf("oidc decrypt secret provider_id=%s: %v", provider.ID, err)
				http.Redirect(w, r, oidcauth.LoginErrorURL(st.RedirectAfter, "token"), http.StatusFound)
				return
			}
		}
		tok, err := oidcauth.ExchangeCode(r.Context(), provider.Issuer, provider.ClientID, secret, oidcauth.CanonicalRedirectURI(), code, st.CodeVerifier, st.Nonce)
		if err != nil {
			log.Printf("oidc exchange failed provider_id=%s", provider.ID)
			codeErr := "token"
			if st.PromptNone {
				codeErr = "sso_silent_failed"
			}
			if audit != nil {
				audit.Outcome = "oidc_" + codeErr
			}
			http.Redirect(w, r, oidcauth.LoginErrorURL(st.RedirectAfter, codeErr), http.StatusFound)
			return
		}
		extra := oidcauth.ParseExtra(provider.Extra)
		claims := oidcauth.ParseClaims(tok.Claims.Raw, provider.EmailClaim, provider.NameClaim, provider.GroupsClaim, extra)
		if claims.Subject == "" {
			claims.Subject = tok.Claims.Subject
		}
		if claims.Issuer == "" {
			claims.Issuer = provider.Issuer
		}
		claims.MergeVerifiedAccessClaims(tok.AccessClaims, provider.GroupsClaim, extra.RolesClaim)

		var result oidcauth.ResolveResult
		run := func(q *db.Queries) error {
			var rerr error
			result, rerr = oidcauth.ResolveOrProvision(r.Context(), q, provider, claims)
			return rerr
		}
		if err := oidcWithTx(r.Context(), queries, run); err != nil {
			log.Printf("oidc provision failed provider_id=%s code=%s", provider.ID, oidcauth.ErrorCode(err))
			if audit != nil {
				audit.Outcome = "oidc_" + oidcauth.ErrorCode(err)
				audit.Email = oidcauth.EmailDomain(claims.Email)
			}
			webhooks.EmitAuthLoginFailed(r.Context(), oidcauth.ErrorCode(err), "")
			http.Redirect(w, r, oidcauth.LoginErrorURL(st.RedirectAfter, oidcauth.ErrorCode(err)), http.StatusFound)
			return
		}

		user := result.User
		user.PasswordHash = ""
		rbac.Shared(queries).Invalidate(user.ID)
		hasAdmin, _ := rbac.Shared(queries).HasPermission(r.Context(), user.ID, rbac.PermUIAdminAccess)
		next := oidcauth.SafeNext(st.RedirectAfter, oidcauth.DefaultNext(hasAdmin))

		accessToken, err := tokenSvc.GenerateToken(user.ID, user.Email, user.Role, accessTokenTTL)
		if err != nil {
			http.Redirect(w, r, oidcauth.LoginErrorURL(st.RedirectAfter, "token"), http.StatusFound)
			return
		}
		auth.SetAuthCookie(w, r, accessToken, int(accessTokenTTL/time.Second))
		setOIDCHintCookie(w, r, provider.ID.String())
		if audit != nil {
			audit.Email = oidcauth.EmailDomain(user.Email)
			audit.UserID = user.ID.String()
			audit.Outcome = result.Outcome
		}
		http.Redirect(w, r, next, http.StatusFound)
	}
}

func resolveOIDCProvider(ctx context.Context, queries *db.Queries, raw string) (db.GratiaOIDCProvider, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		rows, err := queries.ListEnabledOIDCProviders(ctx)
		if err != nil {
			return db.GratiaOIDCProvider{}, err
		}
		for _, p := range rows {
			if p.IsDefault {
				return p, nil
			}
		}
		if len(rows) == 1 {
			return rows[0], nil
		}
		return db.GratiaOIDCProvider{}, oidcauth.ErrProviderDisabled
	}
	if id, err := uuid.Parse(raw); err == nil {
		return queries.GetOIDCProvider(ctx, id)
	}
	return queries.GetOIDCProviderByName(ctx, raw)
}

func oidcWithTx(ctx context.Context, queries *db.Queries, fn func(*db.Queries) error) error {
	if db.Pool == nil {
		return fn(queries)
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func setOIDCStateCookie(w http.ResponseWriter, r *http.Request, state string) {
	http.SetCookie(w, &http.Cookie{
		Name:     oidcStateCookie,
		Value:    state,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   auth.CookieSecure(r),
		Path:     "/api/v1/auth/oidc",
		MaxAge:   int(oidcStateTTL / time.Second),
		Expires:  time.Now().Add(oidcStateTTL),
	})
}

func setOIDCHintCookie(w http.ResponseWriter, r *http.Request, providerID string) {
	http.SetCookie(w, &http.Cookie{
		Name:     oidcHintCookie,
		Value:    providerID,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   auth.CookieSecure(r),
		Path:     "/",
		MaxAge:   int(oidcHintTTL / time.Second),
		Expires:  time.Now().Add(oidcHintTTL),
	})
}

func clearCookie(w http.ResponseWriter, r *http.Request, name, path string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   auth.CookieSecure(r),
		Path:     path,
	})
}
