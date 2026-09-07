package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ToolHTTPKeyPrefix identifies scoped Function URL keys (POST /api/v1/t/{id}).
const ToolHTTPKeyPrefix = "tk_"

type toolHTTPKeyContextKey struct{}

// WithToolHTTPKeyID stores the tool_http_keys.id used for this request.
func WithToolHTTPKeyID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, toolHTTPKeyContextKey{}, id)
}

// ToolHTTPKeyIDFromContext returns the scoped key id when auth was via tk_*.
func ToolHTTPKeyIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(toolHTTPKeyContextKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// GenerateToolHTTPKey creates a plaintext tk_* key and its SHA-256 hash.
func GenerateToolHTTPKey() (plain, prefix, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("generate tool http key: %w", err)
	}
	plain = ToolHTTPKeyPrefix + base64.RawURLEncoding.EncodeToString(buf)
	prefix = plain
	if len(prefix) > 11 {
		prefix = prefix[:11] // tk_ + 8 chars visible
	}
	hash = HashAPIKey(plain)
	return plain, prefix, hash, nil
}

// ToolHTTPKeyAuth is the resolved actor for a valid tk_* Bearer.
type ToolHTTPKeyAuth struct {
	Key        db.GratiaToolHTTPKey
	UserID     uuid.UUID
	EndpointID uuid.UUID
}

// ResolveToolHTTPKey validates a tk_* key (not revoked / not expired).
func ResolveToolHTTPKey(ctx context.Context, queries *db.Queries, apiKey string) (ToolHTTPKeyAuth, error) {
	key := strings.TrimSpace(apiKey)
	var zero ToolHTTPKeyAuth
	if key == "" || !strings.HasPrefix(key, ToolHTTPKeyPrefix) {
		return zero, errors.New("invalid api key format")
	}
	row, err := queries.GetToolHTTPKeyByHash(ctx, HashAPIKey(key))
	if err != nil {
		return zero, errors.New("invalid api key")
	}
	actor := uuid.Nil
	if row.CreatedBy.Valid {
		actor = row.CreatedBy.UUID
		user, uerr := queries.GetUserByID(ctx, actor)
		if uerr != nil || !user.Enabled {
			return zero, errors.New("user disabled")
		}
	}
	_ = queries.TouchToolHTTPKeyLastUsed(ctx, row.ID)
	return ToolHTTPKeyAuth{Key: row, UserID: actor, EndpointID: row.EndpointID}, nil
}

// OptionalExpiresAt converts a pointer time to pgtype.
func OptionalExpiresAt(t *time.Time) pgtype.Timestamptz {
	if t == nil || t.IsZero() {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}
