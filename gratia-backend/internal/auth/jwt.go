package auth

import (
	"errors"
	"fmt"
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

// Claims representa los claims utilizados en los tokens de acceso y refresh.
type Claims struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	Use   string `json:"use,omitempty"` // "access" | "refresh"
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

// ParseAccessToken valida un JWT de acceso (use vacío o "access" por compatibilidad).
func (s *TokenService) ParseAccessToken(tokenString string) (*Claims, error) {
	claims, err := s.parseToken(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.Use != "" && claims.Use != tokenUseAccess {
		return nil, errors.New("not an access token")
	}
	return claims, nil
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
