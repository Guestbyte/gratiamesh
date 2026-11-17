package auth

import (
	"context"

	"github.com/google/uuid"
)

const (
	embedChannelContextKey contextKey = "gratia.embedChannel"
	embedAgentContextKey   contextKey = "gratia.embedAgent"
	channelKindContextKey  contextKey = "gratia.channelKind"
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
