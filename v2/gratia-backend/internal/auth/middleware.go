package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
)

type contextKey string

const (
	userIDContextKey contextKey = "gratia.userID"
	emailContextKey  contextKey = "gratia.email"
)

const authCookieName = "gratia_access_token"

// Middleware valida el token JWT (header Bearer o cookie) y agrega el ID de usuario al contexto.
func (s *TokenService) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := extractTokenFromRequest(r)
		if token == "" {
			http.Error(w, `{"error":"missing token"}`, http.StatusUnauthorized)
			return
		}

		claims, err := s.parseToken(token)
		if err != nil {
			http.Error(w, `{"error":"invalid token"}`, http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), userIDContextKey, claims.Subject)
		ctx = context.WithValue(ctx, emailContextKey, claims.Email)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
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

// SetAuthCookie guarda el access token como cookie HttpOnly.
func SetAuthCookie(w http.ResponseWriter, token string, maxAge int) {
	if token == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    token,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   false,
		Path:     "/",
		MaxAge:   maxAge,
		Expires:  time.Now().Add(time.Duration(maxAge) * time.Second),
	})
}

// ClearAuthCookie invalida la cookie de autenticación.
func ClearAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   false,
		Path:     "/",
	})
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
