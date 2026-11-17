package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// UserAPIKeyPrefix identifica API keys de usuario para /v1/chat/completions.
const UserAPIKeyPrefix = "sl_"

const defaultAPIKeyName = "default"

// ponytail: 30s in-process cache. InvalidateAPIKeyCache on key rotate / user disable.
const apiKeyCacheTTL = 30 * time.Second

type apiKeyHit struct {
	user db.GratiaUser
	exp  time.Time
}

var apiKeyCache sync.Map

func cachedAPIUser(hash string) (db.GratiaUser, bool) {
	v, ok := apiKeyCache.Load(hash)
	if !ok {
		return db.GratiaUser{}, false
	}
	hit := v.(apiKeyHit)
	if time.Now().After(hit.exp) {
		apiKeyCache.Delete(hash)
		return db.GratiaUser{}, false
	}
	return hit.user, true
}

func storeAPIUser(hash string, user db.GratiaUser) {
	apiKeyCache.Store(hash, apiKeyHit{user: user, exp: time.Now().Add(apiKeyCacheTTL)})
}

// InvalidateAPIKeyCache drops every cached sl_* lookup.
func InvalidateAPIKeyCache() {
	apiKeyCache.Range(func(k, _ any) bool {
		apiKeyCache.Delete(k)
		return true
	})
}

// GenerateUserAPIKey crea una clave en texto plano y su hash para almacenar en BD.
func GenerateUserAPIKey() (plain string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate api key: %w", err)
	}
	plain = UserAPIKeyPrefix + base64.RawURLEncoding.EncodeToString(buf)
	hash = HashAPIKey(plain)
	return plain, hash, nil
}

// HashAPIKey devuelve el SHA-256 hex de la clave (lookup en gratia.api_keys).
func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(key)))
	return hex.EncodeToString(sum[:])
}

// CreateDefaultAPIKeyForUser inserta la clave por defecto del usuario si aún no tiene ninguna.
// Devuelve la clave en texto plano solo cuando se crea una nueva.
func CreateDefaultAPIKeyForUser(ctx context.Context, queries *db.Queries, userID uuid.UUID) (string, error) {
	count, err := queries.CountAPIKeysByUser(ctx, userID)
	if err != nil {
		return "", err
	}
	if count > 0 {
		return "", nil
	}
	plain, hash, err := GenerateUserAPIKey()
	if err != nil {
		return "", err
	}
	_, err = queries.CreateAPIKey(ctx, db.CreateAPIKeyParams{
		UserID:  userID,
		KeyHash: hash,
		Name:    pgtype.Text{String: defaultAPIKeyName, Valid: true},
	})
	if err != nil {
		return "", err
	}
	return plain, nil
}

// RegenerateUserAPIKey invalida las claves activas del usuario y crea una nueva por defecto.
// Devuelve la nueva clave en texto plano (única vez visible).
func RegenerateUserAPIKey(ctx context.Context, queries *db.Queries, userID uuid.UUID) (string, error) {
	if err := queries.DisableAPIKeysByUser(ctx, userID); err != nil {
		return "", err
	}
	InvalidateAPIKeyCache()
	plain, hash, err := GenerateUserAPIKey()
	if err != nil {
		return "", err
	}
	_, err = queries.CreateAPIKey(ctx, db.CreateAPIKeyParams{
		UserID:  userID,
		KeyHash: hash,
		Name:    pgtype.Text{String: defaultAPIKeyName, Valid: true},
	})
	if err != nil {
		return "", err
	}
	return plain, nil
}

// EnsureAllUsersHaveAPIKeys crea claves por defecto para usuarios sin ninguna (p. ej. seed root).
func EnsureAllUsersHaveAPIKeys(ctx context.Context, queries *db.Queries) error {
	users, err := queries.ListUsersWithoutAPIKeys(ctx)
	if err != nil {
		return err
	}
	for _, u := range users {
		if _, err := CreateDefaultAPIKeyForUser(ctx, queries, u.ID); err != nil {
			return fmt.Errorf("user %s: %w", u.ID, err)
		}
	}
	return nil
}

// UserFromAPIKey resuelve el usuario asociado a un Bearer sl_*.
func UserFromAPIKey(ctx context.Context, queries *db.Queries, apiKey string) (db.GratiaUser, error) {
	key := strings.TrimSpace(apiKey)
	if key == "" || !strings.HasPrefix(key, UserAPIKeyPrefix) {
		return db.GratiaUser{}, errors.New("invalid api key format")
	}
	hash := HashAPIKey(key)
	if user, ok := cachedAPIUser(hash); ok {
		if !user.Enabled {
			return db.GratiaUser{}, errors.New("user disabled")
		}
		return user, nil
	}
	row, err := queries.GetAPIKeyByHash(ctx, hash)
	if err != nil {
		return db.GratiaUser{}, errors.New("invalid api key")
	}
	user, err := queries.GetUserByID(ctx, row.UserID)
	if err != nil {
		return db.GratiaUser{}, errors.New("invalid api key")
	}
	if !user.Enabled || !row.Enabled {
		return db.GratiaUser{}, errors.New("user disabled")
	}
	_ = subtle.ConstantTimeCompare([]byte(row.KeyHash), []byte(hash))
	storeAPIUser(hash, user)
	return user, nil
}

// ResolveBearer autentica JWT o API key de usuario y devuelve el ID de usuario.
func ResolveBearer(ctx context.Context, queries *db.Queries, tokenSvc *TokenService, token string) (uuid.UUID, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return uuid.Nil, errors.New("missing token")
	}
	if strings.HasPrefix(token, UserAPIKeyPrefix) {
		user, err := UserFromAPIKey(ctx, queries, token)
		if err != nil {
			return uuid.Nil, err
		}
		return user.ID, nil
	}
	if strings.HasPrefix(token, ChannelAPIKeyPrefix) {
		ch, err := ChannelFromAPIKey(ctx, queries, token)
		if err != nil {
			return uuid.Nil, err
		}
		return OwnerUserIDForChannel(ch)
	}
	claims, err := tokenSvc.ParseAccessToken(token)
	if err != nil {
		return uuid.Nil, errors.New("invalid token")
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, errors.New("invalid token subject")
	}
	user, err := queries.GetUserByID(ctx, id)
	if err != nil {
		return uuid.Nil, errors.New("invalid token")
	}
	if !user.Enabled {
		return uuid.Nil, errors.New("user disabled")
	}
	return id, nil
}
