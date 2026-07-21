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
)

// TokenService encapsula la generación y validación de tokens JWT.
type TokenService struct {
	secret []byte
}

// Claims representa los claims utilizados en los tokens de acceso.
type Claims struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	jwt.RegisteredClaims
}

// NewTokenService construye un TokenService solo cuando existe un secreto
// suficientemente fuerte. Fail-closed: sin fallback de desarrollo.
func NewTokenService(secret string) (*TokenService, error) {
	secret = strings.TrimSpace(secret)
	switch {
	case secret == "":
		return nil, errors.New("JWT_SECRET is required")
	case secret == devJWTSecret:
		return nil, errors.New("JWT_SECRET must not use the known development default")
	case len(secret) < MinJWTSecretLength:
		return nil, fmt.Errorf("JWT_SECRET must be at least %d characters", MinJWTSecretLength)
	default:
		return &TokenService{secret: []byte(secret)}, nil
	}
}

// GenerateToken crea un JWT de acceso para el usuario indicado.
func (s *TokenService) GenerateToken(userID uuid.UUID, email, role string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}

	claims := &Claims{
		Email: email,
		Role:  role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

// GenerateRefreshToken genera un identificador único para usar como refresh token.
func (s *TokenService) GenerateRefreshToken(userID uuid.UUID) (string, error) {
	_ = userID // reservado para futuras validaciones/auditoría
	return uuid.NewString(), nil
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
