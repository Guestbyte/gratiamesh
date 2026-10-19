package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/oidc"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/oauth2"
)

const oidcStateCookie = "gratia_oidc_state"

// ListPublicOIDCProviders returns enabled IdPs for the login screen. No secrets.
func ListPublicOIDCProviders(w http.ResponseWriter, r *http.Request) {
	rows, err := db.New(db.Pool).ListEnabledOIDCProviders(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oidc", err)
		return
	}
	items := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]string{"name": row.Name, "issuer": row.Issuer})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// StartOIDCLogin redirects the browser to the IdP with PKCE.
func StartOIDCLogin(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("provider"))
	if name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "provider required")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	provider, err := queries.GetOIDCProviderByName(ctx, name)
	if err != nil || !provider.Enabled {
		httpx.WriteError(w, http.StatusNotFound, "provider not available")
		return
	}
	client := &http.Client{Timeout: 15 * time.Second}
	meta, err := oidc.Discover(ctx, client, provider.Issuer)
	if err != nil {
		log.Printf("oidc: discover %s: %v", provider.Name, err)
		httpx.WriteError(w, http.StatusBadGateway, "identity provider is unreachable")
		return
	}
	pkce, err := oidc.NewPKCE()
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oidc", err)
		return
	}
	next := oidc.SafeNextPath(r.URL.Query().Get("next"))
	_, _ = db.Pool.Exec(ctx, `DELETE FROM gratia.oidc_login_states WHERE expires_at < now()`)
	if err := queries.InsertOIDCLoginState(ctx, db.InsertOIDCLoginStateParams{
		State:        pkce.State,
		ProviderName: provider.Name,
		Verifier:     pkce.Verifier,
		Nonce:        pkce.Nonce,
		NextPath:     next,
		ExpiresAt:    pgtype.Timestamptz{Time: time.Now().Add(10 * time.Minute), Valid: true},
	}); err != nil {
		httpx.WriteInternalError(w, "handlers/oidc", err)
		return
	}
	setOIDCStateCookie(w, r, pkce.State)
	conf := oauthConfig(provider, meta, publicBase(r)+"/api/v1/auth/oidc/callback")
	target := conf.AuthCodeURL(pkce.State,
		oauth2.S256ChallengeOption(pkce.Verifier),
		oauth2.SetAuthURLParam("nonce", pkce.Nonce),
	)
	http.Redirect(w, r, target, http.StatusFound)
}

// OIDCCallbackHandler finishes the code exchange and mints a Gratia session.
func OIDCCallbackHandler(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		qstate := r.URL.Query().Get("state")
		cookie, err := r.Cookie(oidcStateCookie)
		clearOIDCStateCookie(w, r)
		fail := func(code string) {
			http.Redirect(w, r, "/v2/login/?oidc_error="+url.QueryEscape(code), http.StatusFound)
		}
		if err != nil || cookie.Value == "" || cookie.Value != qstate || qstate == "" {
			fail("state")
			return
		}
		if r.URL.Query().Get("error") != "" {
			fail("denied")
			return
		}
		state, err := queries.ConsumeOIDCLoginState(ctx, qstate)
		if err != nil {
			fail("state")
			return
		}
		if strings.HasPrefix(state.NextPath, "/app") {
			fail = func(code string) {
				http.Redirect(w, r, "/app/login/?oidc_error="+url.QueryEscape(code), http.StatusFound)
			}
		}
		provider, err := queries.GetOIDCProviderByName(ctx, state.ProviderName)
		if err != nil || !provider.Enabled {
			fail("provider")
			return
		}
		client := &http.Client{Timeout: 15 * time.Second}
		meta, err := oidc.Discover(ctx, client, provider.Issuer)
		if err != nil {
			log.Printf("oidc: discover callback %s: %v", provider.Name, err)
			fail("token")
			return
		}
		secret := ""
		if len(provider.ClientSecretEnc) > 0 {
			secret, err = webhooks.DecryptSecret(provider.ClientSecretEnc)
			if err != nil {
				log.Printf("oidc: decrypt secret %s: %v", provider.Name, err)
				fail("token")
				return
			}
		}
		redirectURI := publicBase(r) + "/api/v1/auth/oidc/callback"
		raw, err := oidc.ExchangeCode(ctx, client, meta, provider.ClientID, secret, r.URL.Query().Get("code"), state.Verifier, redirectURI)
		if err != nil {
			log.Printf("oidc: exchange %s: %v", provider.Name, err)
			fail("token")
			return
		}
		ident, err := oidc.VerifyIDToken(ctx, client, raw, provider.Issuer, provider.ClientID, state.Nonce, meta.JWKSURL)
		if err != nil {
			log.Printf("oidc: verify %s: %v", provider.Name, err)
			fail("token")
			return
		}
		email := oidc.StringClaim(ident.Claims, provider.EmailClaim)
		if email == "" || !oidc.BoolClaim(ident.Claims, "email_verified") {
			fail("unverified")
			return
		}
		if !oidc.EmailDomainAllowed(email, provider.AllowedEmailDomains) {
			fail("domain")
			return
		}
		user, created, err := resolveOIDCUser(ctx, queries, provider, ident, email)
		if err != nil {
			if errors.Is(err, errOIDCNoAccount) {
				fail("no_account")
				return
			}
			log.Printf("oidc: user %s: %v", provider.Name, err)
			fail("token")
			return
		}
		if !user.Enabled {
			fail("disabled")
			return
		}
		syncOIDCGroups(ctx, queries, user.ID, provider.GroupSyncMode, oidc.StringListClaim(ident.Claims, provider.GroupsClaim))
		access, err := tokenSvc.GenerateToken(user.ID, user.Email, user.Role, accessTokenTTL)
		if err != nil {
			fail("token")
			return
		}
		auth.SetAuthCookie(w, r, access, int(accessTokenTTL/time.Second))
		if created {
			log.Printf("oidc: provisioned user %s via %s", user.Email, provider.Name)
		}
		http.Redirect(w, r, oidc.SafeNextPath(state.NextPath), http.StatusFound)
	}
}

var errOIDCNoAccount = errors.New("oidc: no local account")

func resolveOIDCUser(ctx context.Context, q *db.Queries, provider db.GratiaOidcProvider, ident oidc.Identity, email string) (db.GratiaUser, bool, error) {
	link, err := q.GetOIDCUserLink(ctx, db.GetOIDCUserLinkParams{Issuer: oidc.NormalizeIssuer(provider.Issuer), Subject: ident.Subject})
	if err == nil {
		user, uerr := q.GetUserByID(ctx, link.UserID)
		return user, false, uerr
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return db.GratiaUser{}, false, err
	}
	existing, err := findUserByEmail(ctx, q, email)
	if err == nil {
		if err := q.InsertOIDCUserLink(ctx, db.InsertOIDCUserLinkParams{
			Issuer: oidc.NormalizeIssuer(provider.Issuer), Subject: ident.Subject, UserID: existing.ID,
		}); err != nil {
			return db.GratiaUser{}, false, err
		}
		return existing, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return db.GratiaUser{}, false, err
	}
	if !provider.JitEnabled {
		return db.GratiaUser{}, false, errOIDCNoAccount
	}
	user, err := provisionOIDCUser(ctx, q, provider, ident, email)
	return user, true, err
}

func provisionOIDCUser(ctx context.Context, q *db.Queries, provider db.GratiaOidcProvider, ident oidc.Identity, email string) (db.GratiaUser, error) {
	roleName := strings.TrimSpace(provider.DefaultRole)
	if roleName == "" {
		roleName = "operator"
	}
	role, err := q.GetRoleByName(ctx, roleName)
	if err != nil {
		role, err = q.GetRoleByName(ctx, "readonly")
		if err != nil {
			return db.GratiaUser{}, err
		}
		roleName = "readonly"
	}
	legacy := "user"
	if roleName == "admin" || roleName == "superadmin" {
		legacy = "admin"
	}
	name := oidc.StringClaim(ident.Claims, provider.NameClaim)
	if name == "" {
		name = email
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return db.GratiaUser{}, err
	}
	defer tx.Rollback(ctx)
	qtx := db.New(tx)
	user, err := qtx.CreateOIDCUser(ctx, db.CreateOIDCUserParams{Email: email, Name: name, Role: legacy})
	if err != nil {
		return db.GratiaUser{}, err
	}
	if err := qtx.AssignUserRole(ctx, db.AssignUserRoleParams{UserID: user.ID, RoleID: role.ID}); err != nil {
		return db.GratiaUser{}, err
	}
	if err := qtx.InsertOIDCUserLink(ctx, db.InsertOIDCUserLinkParams{
		Issuer: oidc.NormalizeIssuer(provider.Issuer), Subject: ident.Subject, UserID: user.ID,
	}); err != nil {
		return db.GratiaUser{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return db.GratiaUser{}, err
	}
	return user, nil
}

func syncOIDCGroups(ctx context.Context, q *db.Queries, userID uuid.UUID, mode string, names []string) {
	if mode == "" || mode == "off" || len(names) == 0 {
		return
	}
	addGroups := mode == "groups" || mode == "groups_and_roles"
	addRoles := mode == "roles" || mode == "groups_and_roles"
	for _, name := range names {
		if addGroups {
			if group, err := q.GetUserGroupByName(ctx, name); err == nil {
				_ = q.AddUserGroupMember(ctx, db.AddUserGroupMemberParams{GroupID: group.ID, UserID: userID})
			}
		}
		if addRoles {
			if role, err := q.GetRoleByName(ctx, name); err == nil {
				_ = q.AssignUserRole(ctx, db.AssignUserRoleParams{UserID: userID, RoleID: role.ID})
			}
		}
	}
}

func findUserByEmail(ctx context.Context, q *db.Queries, email string) (db.GratiaUser, error) {
	user, err := q.GetUserByEmail(ctx, email)
	if err == nil {
		return user, nil
	}
	var id uuid.UUID
	qerr := db.Pool.QueryRow(ctx, `SELECT id FROM gratia.users WHERE lower(email) = lower($1)`, email).Scan(&id)
	if qerr != nil {
		return db.GratiaUser{}, qerr
	}
	return q.GetUserByID(ctx, id)
}

func oauthConfig(provider db.GratiaOidcProvider, meta oidc.Metadata, redirectURI string) *oauth2.Config {
	scopes := strings.Fields(provider.Scopes)
	if len(scopes) == 0 {
		scopes = []string{"openid", "email", "profile"}
	}
	return &oauth2.Config{
		ClientID:    provider.ClientID,
		Endpoint:    oauth2.Endpoint{AuthURL: meta.AuthURL, TokenURL: meta.TokenURL},
		RedirectURL: redirectURI,
		Scopes:      scopes,
	}
}

func publicBase(r *http.Request) string {
	proto := "http"
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); forwarded != "" {
		proto = forwarded
	} else if r.TLS != nil || auth.CookieSecure(r) {
		proto = "https"
	}
	host := r.Host
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); forwarded != "" {
		host = forwarded
	}
	return proto + "://" + host
}

func setOIDCStateCookie(w http.ResponseWriter, r *http.Request, state string) {
	http.SetCookie(w, &http.Cookie{
		Name:     oidcStateCookie,
		Value:    state,
		Path:     "/",
		HttpOnly: true,
		Secure:   auth.CookieSecure(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})
}

func clearOIDCStateCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     oidcStateCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   auth.CookieSecure(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}
