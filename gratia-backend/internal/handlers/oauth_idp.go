package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	gratiamiddleware "gratia/internal/middleware"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	oauthAuthCodeTTL     = 60 * time.Second
	oauthRefreshTokenTTL = 30 * 24 * time.Hour
)

var supportedOAuthScopes = map[string]bool{
	"openid":        true,
	"profile":       true,
	"dp:read":       true,
	"dp:write":      true,
	"glossary:read": true,
	"mcp":           true,
}

type oauthClientRow struct {
	ID             uuid.UUID  `json:"id"`
	ClientID       string     `json:"client_id"`
	Name           string     `json:"name"`
	RedirectURIs   []string   `json:"redirect_uris"`
	AllowedOrigins []string   `json:"allowed_origins"`
	AllowedScopes  []string   `json:"allowed_scopes"`
	IsPublic       bool       `json:"is_public"`
	Enabled        bool       `json:"enabled"`
	CreatedBy      *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func oauthIssuerURL(r *http.Request) string {
	if raw := strings.TrimSpace(os.Getenv("GRATIA_PUBLIC_URL")); raw != "" {
		return strings.TrimRight(raw, "/")
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "localhost:8080"
	}
	return scheme + "://" + host
}

func randomOAuthSecret(nBytes int) (plain, hash string, err error) {
	buf := make([]byte, nBytes)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	plain = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(plain))
	return plain, hex.EncodeToString(sum[:]), nil
}

func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

func pkceS256Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func loadOAuthClient(ctx context.Context, clientID string) (oauthClientRow, error) {
	var c oauthClientRow
	err := db.Pool.QueryRow(ctx, `
		SELECT id, client_id, name, redirect_uris, allowed_origins, allowed_scopes, is_public, enabled, created_by, created_at, updated_at
		FROM gratia.oauth_clients WHERE client_id = $1`, clientID,
	).Scan(&c.ID, &c.ClientID, &c.Name, &c.RedirectURIs, &c.AllowedOrigins, &c.AllowedScopes, &c.IsPublic, &c.Enabled, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func exactStringInSlice(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func validateRequestedScopes(requested string, allowed []string) (string, bool) {
	allowSet := map[string]bool{}
	for _, s := range allowed {
		allowSet[strings.TrimSpace(s)] = true
	}
	req := strings.Fields(strings.TrimSpace(requested))
	if len(req) == 0 {
		return strings.Join(allowed, " "), true
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(req))
	for _, s := range req {
		if !allowSet[s] {
			return "", false
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return strings.Join(out, " "), true
}

func writeOAuthError(w http.ResponseWriter, status int, code, desc string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	httpx.WriteJSON(w, status, map[string]string{
		"error":             code,
		"error_description": desc,
	})
}

func userFromOAuthRequest(r *http.Request, queries *db.Queries, tokenSvc *auth.TokenService) (db.GratiaUser, bool) {
	raw := ""
	if authz := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		raw = strings.TrimSpace(authz[7:])
	}
	if raw == "" {
		if c, err := r.Cookie("gratia_access_token"); err == nil {
			raw = strings.TrimSpace(c.Value)
		}
	}
	if raw == "" {
		return db.GratiaUser{}, false
	}
	claims, err := tokenSvc.ParseAccessToken(raw)
	if err != nil {
		return db.GratiaUser{}, false
	}
	uid, err := uuid.Parse(claims.Subject)
	if err != nil {
		return db.GratiaUser{}, false
	}
	u, err := queries.GetUserByID(r.Context(), uid)
	if err != nil || !u.Enabled {
		return db.GratiaUser{}, false
	}
	return u, true
}

// OAuthMetadataHandler GET /.well-known/oauth-authorization-server (RFC 8414)
func OAuthMetadataHandler(w http.ResponseWriter, r *http.Request) {
	iss := oauthIssuerURL(r)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"issuer":                                iss,
		"authorization_endpoint":                iss + "/api/v1/oauth/authorize",
		"token_endpoint":                        iss + "/api/v1/oauth/token",
		"revocation_endpoint":                   iss + "/api/v1/oauth/revoke",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported":                      []string{"openid", "profile", "dp:read", "dp:write", "glossary:read", "mcp"},
	})
}

type oauthAuthParams struct {
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	ResponseType        string `json:"response_type"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Decision            string `json:"decision"`
}

func readOAuthAuthParams(r *http.Request) oauthAuthParams {
	if r.Method == http.MethodGet {
		q := r.URL.Query()
		return oauthAuthParams{
			ClientID:            strings.TrimSpace(q.Get("client_id")),
			RedirectURI:         strings.TrimSpace(q.Get("redirect_uri")),
			ResponseType:        strings.TrimSpace(q.Get("response_type")),
			Scope:               strings.TrimSpace(q.Get("scope")),
			State:               strings.TrimSpace(q.Get("state")),
			CodeChallenge:       strings.TrimSpace(q.Get("code_challenge")),
			CodeChallengeMethod: strings.TrimSpace(q.Get("code_challenge_method")),
		}
	}
	var p oauthAuthParams
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		_ = json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10)).Decode(&p)
		return p
	}
	_ = r.ParseForm()
	return oauthAuthParams{
		ClientID:            strings.TrimSpace(r.FormValue("client_id")),
		RedirectURI:         strings.TrimSpace(r.FormValue("redirect_uri")),
		ResponseType:        strings.TrimSpace(r.FormValue("response_type")),
		Scope:               strings.TrimSpace(r.FormValue("scope")),
		State:               strings.TrimSpace(r.FormValue("state")),
		CodeChallenge:       strings.TrimSpace(r.FormValue("code_challenge")),
		CodeChallengeMethod: strings.TrimSpace(r.FormValue("code_challenge_method")),
		Decision:            strings.TrimSpace(r.FormValue("decision")),
	}
}

func redirectWithOAuthParams(w http.ResponseWriter, r *http.Request, redirectURI string, extra url.Values) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "invalid redirect_uri")
		return
	}
	q := u.Query()
	for k, vs := range extra {
		for _, v := range vs {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// OAuthAuthorizeHandler handles GET and POST /api/v1/oauth/authorize.
func OAuthAuthorizeHandler(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		p := readOAuthAuthParams(r)

		// Validate client_id and exact redirect_uri BEFORE any redirect.
		if p.ClientID == "" || p.RedirectURI == "" {
			writeOAuthError(w, http.StatusBadRequest, "invalid_request", "client_id and redirect_uri are required")
			return
		}
		client, err := loadOAuthClient(ctx, p.ClientID)
		if err != nil || !client.Enabled {
			writeOAuthError(w, http.StatusBadRequest, "invalid_client", "unknown or disabled client_id")
			return
		}
		if !exactStringInSlice(client.RedirectURIs, p.RedirectURI) {
			writeOAuthError(w, http.StatusBadRequest, "invalid_request", "redirect_uri does not match registered client")
			return
		}

		if p.ResponseType != "code" {
			v := url.Values{"error": {"unsupported_response_type"}}
			if p.State != "" {
				v.Set("state", p.State)
			}
			redirectWithOAuthParams(w, r, p.RedirectURI, v)
			return
		}
		if p.CodeChallenge == "" || len(p.CodeChallenge) < 43 || p.CodeChallengeMethod != "S256" {
			v := url.Values{"error": {"invalid_request"}, "error_description": {"PKCE S256 code_challenge required"}}
			if p.State != "" {
				v.Set("state", p.State)
			}
			redirectWithOAuthParams(w, r, p.RedirectURI, v)
			return
		}
		grantedScope, ok := validateRequestedScopes(p.Scope, client.AllowedScopes)
		if !ok {
			v := url.Values{"error": {"invalid_scope"}, "error_description": {"requested scope exceeds client allowed_scopes"}}
			if p.State != "" {
				v.Set("state", p.State)
			}
			redirectWithOAuthParams(w, r, p.RedirectURI, v)
			return
		}

		user, authed := userFromOAuthRequest(r, queries, tokenSvc)
		if !authed {
			if r.Method == http.MethodGet && !strings.Contains(r.Header.Get("Accept"), "application/json") {
				nextURL := "/login?next=" + url.QueryEscape(r.URL.RequestURI())
				http.Redirect(w, r, nextURL, http.StatusFound)
				return
			}
			writeOAuthError(w, http.StatusUnauthorized, "login_required", "authentication required")
			return
		}

		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>Authorize %s</title></head>
<body style="font-family:system-ui,sans-serif;max-width:440px;margin:60px auto;padding:24px;border:1px solid #ddd;border-radius:10px">
<h2>Authorize %s</h2>
<p>Signed in as <strong>%s</strong></p>
<p>Requested scopes: <code>%s</code></p>
<form method="POST" action="/api/v1/oauth/authorize">
<input type="hidden" name="client_id" value="%s">
<input type="hidden" name="redirect_uri" value="%s">
<input type="hidden" name="response_type" value="code">
<input type="hidden" name="scope" value="%s">
<input type="hidden" name="state" value="%s">
<input type="hidden" name="code_challenge" value="%s">
<input type="hidden" name="code_challenge_method" value="S256">
<button type="submit" name="decision" value="approve" style="padding:8px 16px;margin-right:8px">Approve</button>
<button type="submit" name="decision" value="deny" style="padding:8px 16px">Cancel</button>
</form></body></html>`,
				html.EscapeString(client.Name), html.EscapeString(client.Name),
				html.EscapeString(user.Email), html.EscapeString(grantedScope),
				html.EscapeString(p.ClientID), html.EscapeString(p.RedirectURI),
				html.EscapeString(grantedScope), html.EscapeString(p.State),
				html.EscapeString(p.CodeChallenge),
			)
			return
		}

		if strings.EqualFold(p.Decision, "deny") {
			v := url.Values{"error": {"access_denied"}}
			if p.State != "" {
				v.Set("state", p.State)
			}
			redirectWithOAuthParams(w, r, p.RedirectURI, v)
			return
		}

		plainCode, codeHash, err := randomOAuthSecret(32)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/oauth-authorize", err)
			return
		}
		_, err = db.Pool.Exec(ctx, `
			INSERT INTO gratia.oauth_auth_codes (code_hash, client_id, user_id, redirect_uri, scope, code_challenge, code_challenge_method, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, 'S256', $7)`,
			codeHash, client.ClientID, user.ID, p.RedirectURI, grantedScope, p.CodeChallenge, time.Now().Add(oauthAuthCodeTTL),
		)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/oauth-authorize", err)
			return
		}
		v := url.Values{"code": {plainCode}}
		if p.State != "" {
			v.Set("state", p.State)
		}
		redirectWithOAuthParams(w, r, p.RedirectURI, v)
	}
}

type oauthTokenReq struct {
	GrantType    string `json:"grant_type"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	ClientID     string `json:"client_id"`
	CodeVerifier string `json:"code_verifier"`
	RefreshToken string `json:"refresh_token"`
}

func readOAuthTokenReq(r *http.Request) oauthTokenReq {
	var req oauthTokenReq
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		_ = json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10)).Decode(&req)
		return req
	}
	_ = r.ParseForm()
	return oauthTokenReq{
		GrantType:    strings.TrimSpace(r.FormValue("grant_type")),
		Code:         strings.TrimSpace(r.FormValue("code")),
		RedirectURI:  strings.TrimSpace(r.FormValue("redirect_uri")),
		ClientID:     strings.TrimSpace(r.FormValue("client_id")),
		CodeVerifier: strings.TrimSpace(r.FormValue("code_verifier")),
		RefreshToken: strings.TrimSpace(r.FormValue("refresh_token")),
	}
}

// OAuthTokenHandler handles POST /api/v1/oauth/token (authorization_code + PKCE and rotating refresh_token).
func OAuthTokenHandler(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		req := readOAuthTokenReq(r)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")

		switch req.GrantType {
		case "authorization_code":
			handleOAuthAuthCodeGrant(w, r, ctx, queries, tokenSvc, req)
		case "refresh_token":
			handleOAuthRefreshGrant(w, r, ctx, queries, tokenSvc, req)
		default:
			writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "supported: authorization_code, refresh_token")
		}
	}
}

func handleOAuthAuthCodeGrant(w http.ResponseWriter, _ *http.Request, ctx context.Context, queries *db.Queries, tokenSvc *auth.TokenService, req oauthTokenReq) {
	if req.Code == "" || req.ClientID == "" || req.RedirectURI == "" || req.CodeVerifier == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "code, client_id, redirect_uri, and code_verifier are required")
		return
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-token", err)
		return
	}
	defer tx.Rollback(ctx)

	var (
		clientID      string
		userID        uuid.UUID
		redirectURI   string
		scope         string
		codeChallenge string
		familyID      uuid.UUID
		expiresAt     time.Time
		usedAt        *time.Time
	)
	codeHash := sha256Hex(req.Code)
	err = tx.QueryRow(ctx, `
		SELECT client_id, user_id, redirect_uri, scope, code_challenge, family_id, expires_at, used_at
		FROM gratia.oauth_auth_codes WHERE code_hash = $1 FOR UPDATE`, codeHash,
	).Scan(&clientID, &userID, &redirectURI, &scope, &codeChallenge, &familyID, &expiresAt, &usedAt)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "invalid authorization code")
		return
	}
	if usedAt != nil {
		// Code reuse detected: revoke the entire refresh token family minted by this code.
		_, _ = tx.Exec(ctx, "UPDATE gratia.oauth_refresh_tokens SET revoked_at = now() WHERE family_id = $1 AND revoked_at IS NULL", familyID)
		_ = tx.Commit(ctx)
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "authorization code already used")
		return
	}
	if !expiresAt.After(time.Now()) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "authorization code expired")
		return
	}
	if clientID != req.ClientID || redirectURI != req.RedirectURI {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "client_id or redirect_uri mismatch")
		return
	}
	computed := pkceS256Challenge(req.CodeVerifier)
	if subtle.ConstantTimeCompare([]byte(computed), []byte(codeChallenge)) != 1 {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "invalid PKCE code_verifier")
		return
	}

	if _, err := tx.Exec(ctx, "UPDATE gratia.oauth_auth_codes SET used_at = now() WHERE code_hash = $1", codeHash); err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-token", err)
		return
	}
	user, err := queries.GetUserByID(ctx, userID)
	if err != nil || !user.Enabled {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "user disabled")
		return
	}
	var tokenVersion int
	_ = tx.QueryRow(ctx, "SELECT token_version FROM gratia.users WHERE id = $1", userID).Scan(&tokenVersion)
	if tokenVersion <= 0 {
		tokenVersion = 1
	}

	plainRT, rtHash, err := randomOAuthSecret(32)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-token", err)
		return
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gratia.oauth_refresh_tokens (token_hash, family_id, client_id, user_id, scope, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		rtHash, familyID, clientID, userID, scope, time.Now().Add(oauthRefreshTokenTTL),
	); err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-token", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-token", err)
		return
	}

	ttl := auth.OAuthAccessTokenTTL()
	accessToken, err := tokenSvc.GenerateOAuthAccessToken(user.ID, user.Email, user.Role, scope, clientID, tokenVersion, ttl)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-token", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessToken,
		"token_type":    "Bearer",
		"expires_in":    int(ttl.Seconds()),
		"refresh_token": plainRT,
		"scope":         scope,
	})
}

func handleOAuthRefreshGrant(w http.ResponseWriter, _ *http.Request, ctx context.Context, queries *db.Queries, tokenSvc *auth.TokenService, req oauthTokenReq) {
	if req.RefreshToken == "" || req.ClientID == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "refresh_token and client_id are required")
		return
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-refresh", err)
		return
	}
	defer tx.Rollback(ctx)

	var (
		familyID       uuid.UUID
		clientID       string
		userID         uuid.UUID
		scope          string
		expiresAt      time.Time
		revokedAt      *time.Time
		replacedByHash *string
	)
	rtHash := sha256Hex(req.RefreshToken)
	err = tx.QueryRow(ctx, `
		SELECT family_id, client_id, user_id, scope, expires_at, revoked_at, replaced_by_hash
		FROM gratia.oauth_refresh_tokens WHERE token_hash = $1 FOR UPDATE`, rtHash,
	).Scan(&familyID, &clientID, &userID, &scope, &expiresAt, &revokedAt, &replacedByHash)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "invalid refresh_token")
		return
	}
	if clientID != req.ClientID {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "client_id mismatch")
		return
	}
	if revokedAt != nil || replacedByHash != nil {
		// Refresh token reuse detected: revoke entire family.
		_, _ = tx.Exec(ctx, "UPDATE gratia.oauth_refresh_tokens SET revoked_at = now() WHERE family_id = $1 AND revoked_at IS NULL", familyID)
		_ = tx.Commit(ctx)
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "refresh token reuse detected; token family revoked")
		return
	}
	if !expiresAt.After(time.Now()) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "refresh_token expired")
		return
	}

	user, err := queries.GetUserByID(ctx, userID)
	if err != nil || !user.Enabled {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "user disabled")
		return
	}
	var tokenVersion int
	_ = tx.QueryRow(ctx, "SELECT token_version FROM gratia.users WHERE id = $1", userID).Scan(&tokenVersion)
	if tokenVersion <= 0 {
		tokenVersion = 1
	}

	newPlainRT, newHash, err := randomOAuthSecret(32)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-refresh", err)
		return
	}
	if _, err := tx.Exec(ctx,
		"UPDATE gratia.oauth_refresh_tokens SET revoked_at = now(), replaced_by_hash = $2 WHERE token_hash = $1",
		rtHash, newHash,
	); err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-refresh", err)
		return
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO gratia.oauth_refresh_tokens (token_hash, family_id, client_id, user_id, scope, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		newHash, familyID, clientID, userID, scope, time.Now().Add(oauthRefreshTokenTTL),
	); err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-refresh", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-refresh", err)
		return
	}

	ttl := auth.OAuthAccessTokenTTL()
	accessToken, err := tokenSvc.GenerateOAuthAccessToken(user.ID, user.Email, user.Role, scope, clientID, tokenVersion, ttl)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-refresh", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessToken,
		"token_type":    "Bearer",
		"expires_in":    int(ttl.Seconds()),
		"refresh_token": newPlainRT,
		"scope":         scope,
	})
}

// OAuthRevokeHandler POST /api/v1/oauth/revoke (RFC 7009)
func OAuthRevokeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var token string
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		var body struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body)
		token = strings.TrimSpace(body.Token)
	} else {
		_ = r.ParseForm()
		token = strings.TrimSpace(r.FormValue("token"))
	}
	if token != "" {
		hash := sha256Hex(token)
		var familyID uuid.UUID
		if err := db.Pool.QueryRow(ctx, "SELECT family_id FROM gratia.oauth_refresh_tokens WHERE token_hash = $1", hash).Scan(&familyID); err == nil {
			_, _ = db.Pool.Exec(ctx, "UPDATE gratia.oauth_refresh_tokens SET revoked_at = now() WHERE family_id = $1 AND revoked_at IS NULL", familyID)
		}
	}
	w.WriteHeader(http.StatusOK)
}

func validateOAuthClientInput(name string, redirectURIs, allowedOrigins, allowedScopes []string) (string, bool) {
	if strings.TrimSpace(name) == "" {
		return "name is required", false
	}
	if len(redirectURIs) == 0 {
		return "at least one redirect_uri is required", false
	}
	for _, raw := range redirectURIs {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Fragment != "" || strings.Contains(raw, "*") {
			return "invalid redirect_uri: " + raw, false
		}
	}
	for _, o := range allowedOrigins {
		no := strings.TrimSpace(o)
		if no == "*" || strings.Contains(no, "*") {
			return "wildcard origins are not allowed", false
		}
		u, err := url.Parse(no)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return "invalid allowed_origin: " + o, false
		}
	}
	for _, sc := range allowedScopes {
		if !supportedOAuthScopes[strings.TrimSpace(sc)] {
			return "unsupported scope: " + sc, false
		}
	}
	return "", true
}

// ListOAuthClients GET /api/v1/admin/oauth-clients
func ListOAuthClients(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Pool.Query(r.Context(), `
		SELECT id, client_id, name, redirect_uris, allowed_origins, allowed_scopes, is_public, enabled, created_by, created_at, updated_at
		FROM gratia.oauth_clients ORDER BY created_at DESC`)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-clients-list", err)
		return
	}
	defer rows.Close()
	items := []oauthClientRow{}
	for rows.Next() {
		var c oauthClientRow
		if err := rows.Scan(&c.ID, &c.ClientID, &c.Name, &c.RedirectURIs, &c.AllowedOrigins, &c.AllowedScopes, &c.IsPublic, &c.Enabled, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt); err == nil {
			items = append(items, c)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

// CreateOAuthClient POST /api/v1/admin/oauth-clients
func CreateOAuthClient(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req struct {
		ClientID       string   `json:"client_id"`
		Name           string   `json:"name"`
		RedirectURIs   []string `json:"redirect_uris"`
		AllowedOrigins []string `json:"allowed_origins"`
		AllowedScopes  []string `json:"allowed_scopes"`
		IsPublic       *bool    `json:"is_public"`
		Enabled        *bool    `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(req.AllowedScopes) == 0 {
		req.AllowedScopes = []string{"openid", "profile", "dp:read"}
	}
	if req.AllowedOrigins == nil {
		req.AllowedOrigins = []string{}
	}
	if msg, ok := validateOAuthClientInput(req.Name, req.RedirectURIs, req.AllowedOrigins, req.AllowedScopes); !ok {
		httpx.WriteError(w, http.StatusBadRequest, msg)
		return
	}
	cid := strings.TrimSpace(req.ClientID)
	if cid == "" {
		cid = "gratia_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	}
	isPublic := true
	if req.IsPublic != nil {
		isPublic = *req.IsPublic
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	var createdBy *uuid.UUID
	if uidStr, err := auth.CurrentUserID(ctx); err == nil {
		if u, perr := uuid.Parse(uidStr); perr == nil {
			createdBy = &u
		}
	}
	var c oauthClientRow
	err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.oauth_clients (client_id, name, redirect_uris, allowed_origins, allowed_scopes, is_public, enabled, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, client_id, name, redirect_uris, allowed_origins, allowed_scopes, is_public, enabled, created_by, created_at, updated_at`,
		cid, strings.TrimSpace(req.Name), req.RedirectURIs, req.AllowedOrigins, req.AllowedScopes, isPublic, enabled, createdBy,
	).Scan(&c.ID, &c.ClientID, &c.Name, &c.RedirectURIs, &c.AllowedOrigins, &c.AllowedScopes, &c.IsPublic, &c.Enabled, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, "failed to create oauth client (duplicate client_id?)")
		return
	}
	gratiamiddleware.InvalidateCORSOriginsCache()
	audit.Record(ctx, db.New(db.Pool), audit.Event{
		Action: "oauth_client.create", ResourceType: "oauth_client",
		ResourceID: c.ID.String(), Summary: "created oauth client " + c.ClientID,
	})
	httpx.WriteJSON(w, http.StatusCreated, c)
}

// PatchOAuthClient PATCH /api/v1/admin/oauth-clients/{id}
func PatchOAuthClient(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var cur oauthClientRow
	err = db.Pool.QueryRow(ctx, `
		SELECT id, client_id, name, redirect_uris, allowed_origins, allowed_scopes, is_public, enabled, created_by, created_at, updated_at
		FROM gratia.oauth_clients WHERE id = $1`, id,
	).Scan(&cur.ID, &cur.ClientID, &cur.Name, &cur.RedirectURIs, &cur.AllowedOrigins, &cur.AllowedScopes, &cur.IsPublic, &cur.Enabled, &cur.CreatedBy, &cur.CreatedAt, &cur.UpdatedAt)
	if err == pgx.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-clients-patch", err)
		return
	}
	var req struct {
		Name           *string   `json:"name"`
		RedirectURIs   *[]string `json:"redirect_uris"`
		AllowedOrigins *[]string `json:"allowed_origins"`
		AllowedScopes  *[]string `json:"allowed_scopes"`
		Enabled        *bool     `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Name != nil {
		cur.Name = strings.TrimSpace(*req.Name)
	}
	if req.RedirectURIs != nil {
		cur.RedirectURIs = *req.RedirectURIs
	}
	if req.AllowedOrigins != nil {
		cur.AllowedOrigins = *req.AllowedOrigins
	}
	if req.AllowedScopes != nil {
		cur.AllowedScopes = *req.AllowedScopes
	}
	if req.Enabled != nil {
		cur.Enabled = *req.Enabled
	}
	if msg, ok := validateOAuthClientInput(cur.Name, cur.RedirectURIs, cur.AllowedOrigins, cur.AllowedScopes); !ok {
		httpx.WriteError(w, http.StatusBadRequest, msg)
		return
	}
	err = db.Pool.QueryRow(ctx, `
		UPDATE gratia.oauth_clients
		SET name = $2, redirect_uris = $3, allowed_origins = $4, allowed_scopes = $5, enabled = $6, updated_at = now()
		WHERE id = $1
		RETURNING updated_at`,
		id, cur.Name, cur.RedirectURIs, cur.AllowedOrigins, cur.AllowedScopes, cur.Enabled,
	).Scan(&cur.UpdatedAt)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-clients-patch", err)
		return
	}
	gratiamiddleware.InvalidateCORSOriginsCache()
	audit.Record(ctx, db.New(db.Pool), audit.Event{
		Action: "oauth_client.update", ResourceType: "oauth_client",
		ResourceID: id.String(), Summary: "updated oauth client " + cur.ClientID,
	})
	httpx.WriteJSON(w, http.StatusOK, cur)
}

// DeleteOAuthClient DELETE /api/v1/admin/oauth-clients/{id}
func DeleteOAuthClient(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	tag, err := db.Pool.Exec(ctx, "DELETE FROM gratia.oauth_clients WHERE id = $1", id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oauth-clients-delete", err)
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	gratiamiddleware.InvalidateCORSOriginsCache()
	audit.Record(ctx, db.New(db.Pool), audit.Event{
		Action: "oauth_client.delete", ResourceType: "oauth_client",
		ResourceID: id.String(), Summary: "deleted oauth client",
	})
	w.WriteHeader(http.StatusNoContent)
}
