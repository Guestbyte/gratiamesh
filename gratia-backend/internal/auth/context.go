package auth

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

const (
	embedChannelContextKey  contextKey = "gratia.embedChannel"
	embedAgentContextKey    contextKey = "gratia.embedAgent"
	channelKindContextKey   contextKey = "gratia.channelKind"
	tokenScopesContextKey   contextKey = "gratia.tokenScopes"
	allowedDPIDsContextKey  contextKey = "gratia.allowedDPIDs"
	oauthClientIDContextKey contextKey = "gratia.oauthClientID"
)

// ContextWithUserID attaches the authenticated user id to ctx (JWT/API-key shape).
func ContextWithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDContextKey, userID.String())
}

// ContextWithEmbedScope marks a channel-scoped request (api ch_* or web_embed guest).
func ContextWithEmbedScope(ctx context.Context, channelID, agentID uuid.UUID) context.Context {
	return ContextWithChannelScope(ctx, channelID, agentID, "web_embed")
}

// ContextWithChannelScope marks channel id + forced agent + kind (api|web_embed).
func ContextWithChannelScope(ctx context.Context, channelID, agentID uuid.UUID, kind string) context.Context {
	ctx = context.WithValue(ctx, embedChannelContextKey, channelID)
	ctx = context.WithValue(ctx, embedAgentContextKey, agentID)
	if kind != "" {
		ctx = context.WithValue(ctx, channelKindContextKey, kind)
	}
	return ctx
}

// EmbedChannelID returns the channel id when the request used a channel token.
func EmbedChannelID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(embedChannelContextKey).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// EmbedAgentID returns the agent id forced by a channel token.
func EmbedAgentID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(embedAgentContextKey).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// ChannelKind returns api or web_embed when set.
func ChannelKind(ctx context.Context) string {
	s, _ := ctx.Value(channelKindContextKey).(string)
	return s
}

// ContextWithScopes attaches explicit token scopes (OAuth JWT or scoped sl_* key).
func ContextWithScopes(ctx context.Context, scopes []string) context.Context {
	clean := make([]string, 0, len(scopes))
	for _, s := range scopes {
		if t := strings.TrimSpace(s); t != "" {
			clean = append(clean, t)
		}
	}
	return context.WithValue(ctx, tokenScopesContextKey, clean)
}

// TokenScopes returns the explicit scopes on the token and whether scoping is active.
func TokenScopes(ctx context.Context) ([]string, bool) {
	v := ctx.Value(tokenScopesContextKey)
	if v == nil {
		return nil, false
	}
	s, ok := v.([]string)
	return s, ok
}

// HasScope reports whether ctx allows the given scope.
// Unrestricted tokens (console JWTs and legacy unscoped sl_* keys) return true.
func HasScope(ctx context.Context, required string) bool {
	scopes, scoped := TokenScopes(ctx)
	if !scoped {
		return true
	}
	req := strings.TrimSpace(required)
	for _, s := range scopes {
		if s == req {
			return true
		}
	}
	return false
}

// ContextWithAllowedDPIDs restricts a token to a fixed allowlist of Data Product IDs.
func ContextWithAllowedDPIDs(ctx context.Context, ids []uuid.UUID) context.Context {
	cp := append([]uuid.UUID(nil), ids...)
	return context.WithValue(ctx, allowedDPIDsContextKey, cp)
}

// AllowedDPIDs returns the DP allowlist and whether a restriction is active.
func AllowedDPIDs(ctx context.Context) ([]uuid.UUID, bool) {
	v := ctx.Value(allowedDPIDsContextKey)
	if v == nil {
		return nil, false
	}
	ids, ok := v.([]uuid.UUID)
	return ids, ok
}

// IsDPAllowed reports whether ctx may access dpID (true when no allowlist is set).
func IsDPAllowed(ctx context.Context, dpID uuid.UUID) bool {
	ids, restricted := AllowedDPIDs(ctx)
	if !restricted {
		return true
	}
	for _, id := range ids {
		if id == dpID {
			return true
		}
	}
	return false
}

// ContextWithOAuthClientID records the OAuth client_id that minted the token.
func ContextWithOAuthClientID(ctx context.Context, clientID string) context.Context {
	return context.WithValue(ctx, oauthClientIDContextKey, clientID)
}

// OAuthClientID returns the OAuth client_id for OAuth-minted tokens.
func OAuthClientID(ctx context.Context) string {
	s, _ := ctx.Value(oauthClientIDContextKey).(string)
	return s
}
