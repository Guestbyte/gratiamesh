package auth

import (
	"context"
	"log"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5/middleware"
)

// ChatAuthMiddleware exige Bearer JWT o API key de usuario (sl_*) en chat completions.
func ChatAuthMiddleware(queries *db.Queries, tokenSvc *TokenService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := extractTokenFromRequest(r)
			userID, err := ResolveBearer(r.Context(), queries, tokenSvc, token)
			if err != nil {
				authKind := "jwt"
				if strings.HasPrefix(strings.TrimSpace(token), UserAPIKeyPrefix) {
					authKind = "api_key"
				}
				log.Printf("[chat] req_id=%s auth=failed auth_kind=%s error=%q",
					middleware.GetReqID(r.Context()), authKind, err.Error())
				httpx.WriteErrorFromErr(w, http.StatusUnauthorized, err)
				return
			}
			ctx := context.WithValue(r.Context(), userIDContextKey, userID.String())
			if strings.HasPrefix(strings.TrimSpace(token), ChannelAPIKeyPrefix) {
				if ch, err := ChannelFromAPIKey(r.Context(), queries, token); err == nil {
					_ = queries.TouchAgentChannelUsed(r.Context(), ch.ID)
					ctx = ContextWithChannelScope(ctx, ch.ID, ch.AgentID, "api")
				}
			} else if claims, err := tokenSvc.ParseAccessToken(token); err == nil {
				ctx = attachEmbedClaims(ctx, claims)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
