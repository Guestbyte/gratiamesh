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

// 30s in-process cache. InvalidateAPIKeyCache on key rotate / user disable.
const apiKeyCacheTTL = 30 * time.Second

// APIKeyMeta holds the resolved user and optional scope/DP restrictions for an sl_* key.
type APIKeyMeta struct {
	KeyID        uuid.UUID
	User         db.GratiaUser
	Scopes       []string
	HasScopes    bool
	AllowedDPIDs []uuid.UUID
	HasDPFilter  bool
	ExpiresAt    *time.Time
}

type apiKeyHit struct {
	meta APIKeyMeta
	exp  time.Time
}

var apiKeyCache sync.Map

func cachedAPIKey(hash string) (APIKeyMeta, bool) {
	v, ok := apiKeyCache.Load(hash)
	if !ok {
		return APIKeyMeta{}, false
	}
	hit := v.(apiKeyHit)
	now := time.Now()
	if now.After(hit.exp) || (hit.meta.ExpiresAt != nil && !hit.meta.ExpiresAt.After(now)) {
		apiKeyCache.Delete(hash)
		return APIKeyMeta{}, false
	}
	return hit.meta, true
}

func storeAPIKey(hash string, meta APIKeyMeta) {
	exp := time.Now().Add(apiKeyCacheTTL)
	if meta.ExpiresAt != nil && meta.ExpiresAt.Before(exp) {
		exp = *meta.ExpiresAt
	}
	apiKeyCache.Store(hash, apiKeyHit{meta: meta, exp: exp})
}


func cachedAPIUser(hash string) (db.GratiaUser, bool) {
	meta, ok := cachedAPIKey(hash)
	return meta.User, ok
}

func storeAPIUser(hash string, user db.GratiaUser) {
	storeAPIKey(hash, APIKeyMeta{User: user})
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

// APIKeyAuth resolves the user and optional scopes/allowed_dp_ids for an sl_* key,
// enforcing enabled status and expires_at.
func APIKeyAuth(ctx context.Context, queries *db.Queries, apiKey string) (APIKeyMeta, error) {
	key := strings.TrimSpace(apiKey)
	if key == "" || !strings.HasPrefix(key, UserAPIKeyPrefix) {
		return APIKeyMeta{}, errors.New("invalid api key format")
	}
	hash := HashAPIKey(key)
	if meta, ok := cachedAPIKey(hash); ok {
		if !meta.User.Enabled {
			return APIKeyMeta{}, errors.New("user disabled")
		}
		return meta, nil
	}
	row, err := queries.GetAPIKeyByHash(ctx, hash)
	if err != nil {
		return APIKeyMeta{}, errors.New("invalid api key")
	}
	if !row.Enabled {
		return APIKeyMeta{}, errors.New("api key disabled")
	}
	var expiresAt *time.Time
	if row.ExpiresAt.Valid {
		t := row.ExpiresAt.Time
		if !t.After(time.Now()) {
			return APIKeyMeta{}, errors.New("api key expired")
		}
		expiresAt = &t
	}
	user, err := queries.GetUserByID(ctx, row.UserID)
	if err != nil {
		return APIKeyMeta{}, errors.New("invalid api key")
	}
	if !user.Enabled {
		return APIKeyMeta{}, errors.New("user disabled")
	}
	_ = subtle.ConstantTimeCompare([]byte(row.KeyHash), []byte(hash))

	meta := APIKeyMeta{
		KeyID:     row.ID,
		User:      user,
		ExpiresAt: expiresAt,
	}
	if db.Pool != nil {
		var scopes []string
		var dpIDs []uuid.UUID
		if serr := db.Pool.QueryRow(ctx,
			"SELECT scopes, allowed_dp_ids FROM gratia.api_keys WHERE id = $1", row.ID,
		).Scan(&scopes, &dpIDs); serr == nil {
			if scopes != nil {
				meta.Scopes = scopes
				meta.HasScopes = true
			}
			if dpIDs != nil {
				meta.AllowedDPIDs = dpIDs
				meta.HasDPFilter = true
			}
		}
	}
	storeAPIKey(hash, meta)
	return meta, nil
}

// UserFromAPIKey resuelve el usuario asociado a un Bearer sl_*.
func UserFromAPIKey(ctx context.Context, queries *db.Queries, apiKey string) (db.GratiaUser, error) {
	meta, err := APIKeyAuth(ctx, queries, apiKey)
	if err != nil {
		return db.GratiaUser{}, err
	}
	return meta.User, nil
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
