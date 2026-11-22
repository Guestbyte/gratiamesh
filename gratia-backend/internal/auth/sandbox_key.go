package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// SandboxKeyPrefix identifies per-sandbox runtime identity (sb_*).
const SandboxKeyPrefix = "sb_"

type sandboxIDContextKey struct{}
type sandboxDepthContextKey struct{}
type sandboxTriggeredByContextKey struct{}

// WithSandboxID stores the authenticated sandbox id.
func WithSandboxID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, sandboxIDContextKey{}, id)
}

// SandboxIDFromContext returns sandbox id when auth was via sb_*.
func SandboxIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(sandboxIDContextKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// WithSandboxDepth stores helper reentry depth (default 0 at edge).
func WithSandboxDepth(ctx context.Context, depth int) context.Context {
	return context.WithValue(ctx, sandboxDepthContextKey{}, depth)
}

// SandboxDepthFromContext returns nested Execute depth.
func SandboxDepthFromContext(ctx context.Context) int {
	d, _ := ctx.Value(sandboxDepthContextKey{}).(int)
	if d < 0 {
		return 0
	}
	return d
}

// WithSandboxTriggeredBy stores optional human/api actor id for audit.
func WithSandboxTriggeredBy(ctx context.Context, id string) context.Context {
	id = strings.TrimSpace(id)
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, sandboxTriggeredByContextKey{}, id)
}

// SandboxTriggeredByFromContext returns optional triggered_by string.
func SandboxTriggeredByFromContext(ctx context.Context) string {
	s, _ := ctx.Value(sandboxTriggeredByContextKey{}).(string)
	return s
}

// GenerateSandboxKey creates a plaintext sb_* key and its SHA-256 hash.
func GenerateSandboxKey() (plain, prefix, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("generate sandbox key: %w", err)
	}
	plain = SandboxKeyPrefix + base64.RawURLEncoding.EncodeToString(buf)
	prefix = plain
	if len(prefix) > 11 {
		prefix = prefix[:11]
	}
	hash = HashAPIKey(plain)
	return plain, prefix, hash, nil
}

// ResolveSandboxKey validates sb_* against sandboxes.runtime_key_hash.
func ResolveSandboxKey(ctx context.Context, queries *db.Queries, apiKey string) (db.GratiaSandbox, error) {
	key := strings.TrimSpace(apiKey)
	var zero db.GratiaSandbox
	if key == "" || !strings.HasPrefix(key, SandboxKeyPrefix) {
		return zero, errors.New("invalid sandbox key format")
	}
	row, err := queries.GetSandboxByRuntimeKeyHash(ctx, pgtype.Text{String: HashAPIKey(key), Valid: true})
	if err != nil {
		return zero, errors.New("invalid sandbox key")
	}
	return row, nil
}
