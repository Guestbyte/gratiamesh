package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
)

// AuthRequest representa login/register payload.
type AuthRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name,omitempty"`
}

// AuthResponse representa la respuesta de auth.
type AuthResponse struct {
	User         db.GratiaUser `json:"user"`
	AccessToken  string        `json:"access_token"`
	RefreshToken string        `json:"refresh_token,omitempty"`
}

// RegisterHandler crea un nuevo usuario.
func RegisterHandler(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AuthRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"Invalid request"}`, http.StatusBadRequest)
			return
		}

		if req.Email == "" || req.Password == "" {
			http.Error(w, `{"error":"Email and password required"}`, http.StatusBadRequest)
			return
		}

		// Hash password
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			http.Error(w, `{"error":"Failed to hash password"}`, http.StatusInternalServerError)
			return
		}

		// Crear usuario
		user, err := queries.CreateUser(r.Context(), db.CreateUserParams{
			Email:        req.Email,
			Name:         req.Name,
			PasswordHash: hash,
			Role:         "user",
		})
		if err != nil {
			http.Error(w, `{"error":"User already exists"}`, http.StatusConflict)
			return
		}

		// Generar tokens
		accessToken, err := tokenSvc.GenerateToken(user.ID, user.Email, user.Role, 24*time.Hour)
		if err != nil {
			http.Error(w, `{"error":"Failed to generate token"}`, http.StatusInternalServerError)
			return
		}

		refreshToken, err := tokenSvc.GenerateRefreshToken(user.ID)
		if err != nil {
			http.Error(w, `{"error":"Failed to generate refresh token"}`, http.StatusInternalServerError)
			return
		}

		// Set cookie
		auth.SetAuthCookie(w, accessToken, 86400) // 24h

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(AuthResponse{
			User:         user,
			AccessToken:  accessToken,
			RefreshToken: refreshToken,
		})
	}
}

// LoginHandler autentica un usuario existente.
func LoginHandler(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AuthRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"Invalid request"}`, http.StatusBadRequest)
			return
		}

		if req.Email == "" || req.Password == "" {
			http.Error(w, `{"error":"Email and password required"}`, http.StatusBadRequest)
			return
		}

		// Buscar usuario por email
		user, err := queries.GetUserByEmail(r.Context(), req.Email)
		if err != nil {
			http.Error(w, `{"error":"Invalid credentials"}`, http.StatusUnauthorized)
			return
		}

		// Verificar password
		valid, err := auth.VerifyPassword(req.Password, user.PasswordHash)
		if err != nil || !valid {
			http.Error(w, `{"error":"Invalid credentials"}`, http.StatusUnauthorized)
			return
		}

		// Generar tokens
		accessToken, err := tokenSvc.GenerateToken(user.ID, user.Email, user.Role, 24*time.Hour)
		if err != nil {
			http.Error(w, `{"error":"Failed to generate token"}`, http.StatusInternalServerError)
			return
		}

		refreshToken, err := tokenSvc.GenerateRefreshToken(user.ID)
		if err != nil {
			http.Error(w, `{"error":"Failed to generate refresh token"}`, http.StatusInternalServerError)
			return
		}

		// Set cookie
		auth.SetAuthCookie(w, accessToken, 86400)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(AuthResponse{
			User:         user,
			AccessToken:  accessToken,
			RefreshToken: refreshToken,
		})
	}
}

// LogoutHandler limpia la cookie de auth.
func LogoutHandler(w http.ResponseWriter, r *http.Request) {
	auth.ClearAuthCookie(w)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Logged out"})
}

// MeHandler devuelve el usuario actual.
func MeHandler(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}

		id, err := uuid.Parse(userID)
		if err != nil {
			http.Error(w, `{"error":"Invalid user ID"}`, http.StatusBadRequest)
			return
		}

		user, err := queries.GetUserByID(r.Context(), id)
		if err != nil {
			http.Error(w, `{"error":"User not found"}`, http.StatusNotFound)
			return
		}

		// No devolver password hash
		user.PasswordHash = ""

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(user)
	}
}
