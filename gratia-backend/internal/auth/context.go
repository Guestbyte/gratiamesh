package auth

import (
	"context"

	"github.com/google/uuid"
)

// ContextWithUserID attaches the authenticated user id to ctx (JWT/API-key shape).
func ContextWithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDContextKey, userID.String())
}
