package auth

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/google/uuid"
)

type contextKey string

const (
	userIDContextKey contextKey = "gratia.userID"
	emailContextKey  contextKey = "gratia.email"
)

const authCookieName = "gratia_access_token"

// Middleware valida el token JWT (header Bearer o cookie) y agrega el ID de usuario al contexto.
func (s *TokenService) Middleware(queries *db.Queries) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := extractTokenFromRequest(r)
			if token == "" {
				httpx.WriteError(w, http.StatusUnauthorized, "missing token")
				return
			}

			if strings.HasPrefix(token, UserAPIKeyPrefix) {
				meta, err := APIKeyAuth(r.Context(), queries, token)
				if err != nil {
					httpx.WriteErrorFromErr(w, http.StatusUnauthorized, err)
					return
				}
				ctx := context.WithValue(r.Context(), userIDContextKey, meta.User.ID.String())
				ctx = context.WithValue(ctx, emailContextKey, meta.User.Email)
				if meta.HasScopes {
					ctx = ContextWithScopes(ctx, meta.Scopes)
				}
				if meta.HasDPFilter {
					ctx = ContextWithAllowedDPIDs(ctx, meta.AllowedDPIDs)
				}
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			if strings.HasPrefix(token, ChannelAPIKeyPrefix) {
				ch, err := ChannelFromAPIKey(r.Context(), queries, token)
				if err != nil {
					httpx.WriteErrorFromErr(w, http.StatusUnauthorized, err)
					return
				}
				ownerID, err := OwnerUserIDForChannel(ch)
				if err != nil {
					httpx.WriteError(w, http.StatusUnauthorized, "invalid channel api key")
					return
				}
				user, err := queries.GetUserByID(r.Context(), ownerID)
				if err != nil || !user.Enabled {
					httpx.WriteError(w, http.StatusUnauthorized, "user disabled")
					return
				}
				_ = queries.TouchAgentChannelUsed(r.Context(), ch.ID)
				ctx := context.WithValue(r.Context(), userIDContextKey, ownerID.String())
				ctx = context.WithValue(ctx, emailContextKey, user.Email)
				ctx = ContextWithChannelScope(ctx, ch.ID, ch.AgentID, "api")
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			claims, err := s.ParseAccessToken(token)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "invalid token")
				return
			}
			userID, err := uuid.Parse(claims.Subject)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "invalid token")
				return
			}
			user, err := queries.GetUserByID(r.Context(), userID)
			if err != nil || !user.Enabled {
				httpx.WriteError(w, http.StatusUnauthorized, "user disabled")
				return
			}

			if claims.TokenVersion > 0 && db.Pool != nil {
				var dbTV int
				if err := db.Pool.QueryRow(r.Context(), "SELECT token_version FROM gratia.users WHERE id = $1", userID).Scan(&dbTV); err == nil && dbTV != claims.TokenVersion {
					httpx.WriteError(w, http.StatusUnauthorized, "token revoked")
					return
				}
			}

			ctx := context.WithValue(r.Context(), userIDContextKey, claims.Subject)
			ctx = context.WithValue(ctx, emailContextKey, claims.Email)
			ctx = attachEmbedClaims(ctx, claims)
			if strings.TrimSpace(claims.Scope) != "" {
				ctx = ContextWithScopes(ctx, strings.Fields(claims.Scope))
			}
			if strings.TrimSpace(claims.ClientID) != "" {
				ctx = ContextWithOAuthClientID(ctx, claims.ClientID)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func attachEmbedClaims(ctx context.Context, claims *Claims) context.Context {
	if claims == nil || claims.Use != tokenUseEmbed {
		return ctx
	}
	chID, err1 := uuid.Parse(claims.EmbedChannelID)
	agID, err2 := uuid.Parse(claims.EmbedAgentID)
	if err1 != nil || err2 != nil {
		return ctx
	}
	return ContextWithEmbedScope(ctx, chID, agID)
}

// CurrentUserID recupera el identificador del usuario autenticado desde el contexto.
func CurrentUserID(ctx context.Context) (string, error) {
	raw := ctx.Value(userIDContextKey)
	if raw == nil {
		return "", errors.New("user id not found in context")
	}
	id, ok := raw.(string)
	if !ok || id == "" {
		return "", errors.New("invalid user id in context")
	}
	return id, nil
}

// SetAuthCookie guarda el access token como cookie HTTPOnly.
// Secure defaults to true behind TLS / X-Forwarded-Proto=https; override with
// GRATIA_COOKIE_SECURE=true|false.
func SetAuthCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	if token == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    token,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   CookieSecure(r),
		Path:     "/",
		MaxAge:   maxAge,
		Expires:  time.Now().Add(time.Duration(maxAge) * time.Second),
	})
}

// ClearAuthCookie invalida la cookie de autenticación.
func ClearAuthCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   CookieSecure(r),
		Path:     "/",
	})
}

// CookieSecure reports whether Set-Cookie should include the Secure flag.
func CookieSecure(r *http.Request) bool {
	if v := strings.TrimSpace(os.Getenv("GRATIA_COOKIE_SECURE")); v != "" {
		return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
	}
	if r == nil {
		return true
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func extractTokenFromRequest(r *http.Request) string {
	authz := r.Header.Get("Authorization")
	if authz != "" {
		if strings.HasPrefix(strings.ToLower(authz), "bearer ") {
			return strings.TrimSpace(authz[7:])
		}
	}

	if cookie, err := r.Cookie(authCookieName); err == nil {
		return cookie.Value
	}
	return ""
}

// RequireScope enforces an OAuth/API-key scope (intersected with RBAC).
// Unrestricted sessions pass through; scoped tokens without the required scope get 403.
func RequireScope(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !HasScope(r.Context(), scope) {
				httpx.WriteError(w, http.StatusForbidden, "insufficient_scope: "+scope)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// BumpUserTokenVersion increments gratia.users.token_version so existing OAuth JWTs are rejected.
func BumpUserTokenVersion(ctx context.Context, userID uuid.UUID) error {
	if db.Pool == nil {
		return nil
	}
	_, err := db.Pool.Exec(ctx, "UPDATE gratia.users SET token_version = token_version + 1 WHERE id = $1", userID)
	return err
}
