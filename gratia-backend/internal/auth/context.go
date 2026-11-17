package auth

import (
	"context"

	"github.com/google/uuid"
)

const (
	embedChannelContextKey contextKey = "gratia.embedChannel"
	embedAgentContextKey   contextKey = "gratia.embedAgent"
)

// ContextWithUserID attaches the authenticated user id to ctx (JWT/API-key shape).
func ContextWithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDContextKey, userID.String())
}

// ContextWithEmbedScope marks a web_embed guest token (channel + forced agent).
func ContextWithEmbedScope(ctx context.Context, channelID, agentID uuid.UUID) context.Context {
	ctx = context.WithValue(ctx, embedChannelContextKey, channelID)
	ctx = context.WithValue(ctx, embedAgentContextKey, agentID)
	return ctx
}

// EmbedChannelID returns the embed channel id when the request used a guest token.
func EmbedChannelID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(embedChannelContextKey).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// EmbedAgentID returns the agent id forced by an embed guest token.
func EmbedAgentID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(embedAgentContextKey).(uuid.UUID)
	return id, ok && id != uuid.Nil
}
