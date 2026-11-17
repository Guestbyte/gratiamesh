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

// ChannelAPIKeyPrefix scopes /v1 calls to a single agent channel (ch_*).
const ChannelAPIKeyPrefix = "ch_"

// GenerateChannelAPIKey mints a ch_* plaintext + SHA-256 hash.
func GenerateChannelAPIKey() (plain, hash, prefix string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("generate channel api key: %w", err)
	}
	plain = ChannelAPIKeyPrefix + base64.RawURLEncoding.EncodeToString(buf)
	hash = HashAPIKey(plain)
	prefix = plain
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	return plain, hash, prefix, nil
}

// ChannelFromAPIKey loads an enabled api channel by ch_* key.
func ChannelFromAPIKey(ctx context.Context, queries *db.Queries, key string) (db.GratiaAgentChannel, error) {
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, ChannelAPIKeyPrefix) {
		return db.GratiaAgentChannel{}, errors.New("invalid channel api key")
	}
	ch, err := queries.GetAgentChannelByAPIKeyHash(ctx, pgtype.Text{String: HashAPIKey(key), Valid: true})
	if err != nil {
		return db.GratiaAgentChannel{}, errors.New("invalid channel api key")
	}
	return ch, nil
}

// OwnerUserIDForChannel returns created_by or error if missing.
func OwnerUserIDForChannel(ch db.GratiaAgentChannel) (uuid.UUID, error) {
	if !ch.CreatedBy.Valid {
		return uuid.Nil, errors.New("channel has no owner")
	}
	return ch.CreatedBy.UUID, nil
}
