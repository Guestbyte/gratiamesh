package auth

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	MinJWTSecretLength = 32
	devJWTSecret       = "gratia-dev-secret"

	tokenUseAccess  = "access"
	tokenUseRefresh = "refresh"
	refreshTokenTTL = 7 * 24 * time.Hour
)

// TokenService encapsula la generación y validación de tokens JWT.
type TokenService struct {
	secret []byte
}

const tokenUseEmbed = "embed"

// Claims representa los claims utilizados en los tokens de acceso y refresh.
type Claims struct {
	Email          string `json:"email"`
	Role           string `json:"role"`
	Use            string `json:"use,omitempty"` // "access" | "refresh" | "embed"
	EmbedChannelID string `json:"emb,omitempty"`
	EmbedAgentID   string `json:"aid,omitempty"`
	Scope          string `json:"scope,omitempty"`
	ClientID       string `json:"client_id,omitempty"`
	TokenVersion   int    `json:"tv,omitempty"`
	jwt.RegisteredClaims
}

// NewTokenService construye un TokenService solo cuando existe un secreto
// suficientemente fuerte. Fail-closed: sin fallback de desarrollo.
func NewTokenService(secret string) (*TokenService, error) {
	secret = strings.TrimSpace(secret)
	switch {
	case secret == "":
		return nil, errors.New("JWT_SECRET is required")
	case len(secret) < MinJWTSecretLength:
		return nil, fmt.Errorf("JWT_SECRET must be at least %d characters", MinJWTSecretLength)
	case isWeakJWTSecret(secret):
		return nil, errors.New("JWT_SECRET must not use a known development or placeholder value")
	default:
		return &TokenService{secret: []byte(secret)}, nil
	}
}

func isWeakJWTSecret(secret string) bool {
	normalized := strings.ToLower(strings.TrimSpace(secret))
	if normalized == devJWTSecret {
		return true
	}
	for _, marker := range []string{"change-me", "changeme", "change-in-prod", "dev-secret", "prod-local", "example", "placeholder", "replace-this"} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

// GenerateToken crea un JWT de acceso para el usuario indicado.
func (s *TokenService) GenerateToken(userID uuid.UUID, email, role string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}

	claims := &Claims{
		Email: email,
		Role:  role,
		Use:   tokenUseAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

// GenerateRefreshToken crea un JWT de refresh (TTL 7d) para renovar el access token.
func (s *TokenService) GenerateRefreshToken(userID uuid.UUID, email, role string) (string, error) {
	claims := &Claims{
		Email: email,
		Role:  role,
		Use:   tokenUseRefresh,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(refreshTokenTTL)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

// ParseRefreshToken valida un JWT de refresh y devuelve sus claims.
func (s *TokenService) ParseRefreshToken(tokenString string) (*Claims, error) {
	claims, err := s.parseToken(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.Use != tokenUseRefresh {
		return nil, errors.New("not a refresh token")
	}
	return claims, nil
}

// ParseAccessToken valida un JWT de acceso (use vacío o "access" por compatibilidad)
// o un token de canal embed (use=embed) para /api/v1/chat y /agents/.../run.
func (s *TokenService) ParseAccessToken(tokenString string) (*Claims, error) {
	claims, err := s.parseToken(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.Use != "" && claims.Use != tokenUseAccess && claims.Use != tokenUseEmbed {
		return nil, errors.New("not an access token")
	}
	return claims, nil
}

// GenerateEmbedToken mints a short-lived guest JWT for a web_embed channel.
// Subject is the channel owner (created_by) so RBAC/chat sessions keep a real user_id.
func (s *TokenService) GenerateEmbedToken(ownerID uuid.UUID, email, role, channelID, agentID string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = time.Hour
	}
	claims := &Claims{
		Email:          email,
		Role:           role,
		Use:            tokenUseEmbed,
		EmbedChannelID: channelID,
		EmbedAgentID:   agentID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   ownerID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}


// OAuthAccessTokenTTL returns the configured OAuth Bearer JWT lifetime (default 15m).
func OAuthAccessTokenTTL() time.Duration {
	if raw := strings.TrimSpace(os.Getenv("GRATIA_OAUTH_ACCESS_TOKEN_TTL")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d >= time.Minute && d <= time.Hour {
			return d
		}
	}
	return 15 * time.Minute
}

// GenerateOAuthAccessToken mints a short-lived Bearer JWT for an OAuth 2.0 client.
func (s *TokenService) GenerateOAuthAccessToken(userID uuid.UUID, email, role, scope, clientID string, tokenVersion int, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = OAuthAccessTokenTTL()
	}
	claims := &Claims{
		Email:        email,
		Role:         role,
		Use:          tokenUseAccess,
		Scope:        strings.TrimSpace(scope),
		ClientID:     strings.TrimSpace(clientID),
		TokenVersion: tokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

func (s *TokenService) parseToken(tokenString string) (*Claims, error) {
	if tokenString == "" {
		return nil, errors.New("token required")
	}

	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
