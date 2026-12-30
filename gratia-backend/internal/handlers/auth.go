package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/alerts"
	platformaudit "gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	gratiamiddleware "gratia/internal/middleware"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

// updatePasswordHashIfCurrent upgrades a password hash only if the verified hash
// is still current, so a concurrent password reset cannot be overwritten.
func updatePasswordHashIfCurrent(ctx context.Context, id uuid.UUID, currentHash, nextHash string) (bool, error) {
	tag, err := db.Pool.Exec(ctx, `
		UPDATE gratia.users
		SET password_hash = $3, updated_at = now()
		WHERE id = $1 AND password_hash = $2`, id, currentHash, nextHash)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// AuthRequest representa login/register payload.
type AuthRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name,omitempty"`
}

// AuthResponse representa la respuesta de auth.
// Access/refresh tokens are omitted by default (cookie-only browser login; H9).
// Clients that need a Bearer JWT (CLI) must send X-Gratia-Token-In-Body: 1
// or ?include_token=1.
type AuthResponse struct {
	User         db.GratiaUser `json:"user"`
	AccessToken  string        `json:"access_token,omitempty"`
	RefreshToken string        `json:"refresh_token,omitempty"`
}

const accessTokenTTL = 15 * time.Minute

const tokenInBodyHeader = "X-Gratia-Token-In-Body"

func wantTokenInBody(r *http.Request) bool {
	if r.Header.Get(tokenInBodyHeader) == "1" {
		return true
	}
	return r.URL.Query().Get("include_token") == "1"
}

func buildAuthResponse(r *http.Request, user db.GratiaUser, accessToken, refreshToken string) AuthResponse {
	resp := AuthResponse{User: user}
	if wantTokenInBody(r) {
		resp.AccessToken = accessToken
		resp.RefreshToken = refreshToken
	}
	return resp
}

// RegisterHandler crea un nuevo usuario.
func RegisterHandler(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// El middleware RegisterAuditLogger inyecta el slot de auditoría en el
		// contexto. Aquí lo poblamos para que aparezca en el log.
		audit := gratiamiddleware.LoginAuditFromContext(r.Context())
		var emailForAudit string

		var req AuthRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.Outcome = gratiamiddleware.RegisterOutcomeInvalidBody
			}
			httpx.WriteError(w, http.StatusBadRequest, "Invalid request")
			return
		}
		emailForAudit = req.Email

		if req.Email == "" || req.Password == "" {
			if audit != nil {
				audit.Email = emailForAudit
				audit.Outcome = gratiamiddleware.RegisterOutcomeMissingFields
			}
			httpx.WriteError(w, http.StatusBadRequest, "Email and password required")
			return
		}

		// Hash password
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.Outcome = gratiamiddleware.RegisterOutcomeHashError
			}
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to hash password")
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
			// Mantener el comportamiento previo: cualquier fallo de CreateUser
			// (email duplicado u otro error) devuelve 409 + outcome=duplicate_email.
			// Refinar a 23505 vs 500 queda fuera del scope de este cambio.
			if audit != nil {
				audit.Email = emailForAudit
				audit.Outcome = gratiamiddleware.RegisterOutcomeDuplicateEmail
			}
			httpx.WriteError(w, http.StatusConflict, "User already exists")
			return
		}

		apiKey, _ := auth.CreateDefaultAPIKeyForUser(r.Context(), queries, user.ID)
		user.PasswordHash = ""

		// Generar tokens
		accessToken, err := tokenSvc.GenerateToken(user.ID, user.Email, user.Role, accessTokenTTL)
		if err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.UserID = user.ID.String()
				audit.Outcome = gratiamiddleware.RegisterOutcomeTokenError
			}
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to generate token")
			return
		}

		refreshToken, err := tokenSvc.GenerateRefreshToken(user.ID, user.Email, user.Role)
		if err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.UserID = user.ID.String()
				audit.Outcome = gratiamiddleware.RegisterOutcomeTokenError
			}
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to generate refresh token")
			return
		}

		// Set cookie
		auth.SetAuthCookie(w, r, accessToken, int(accessTokenTTL/time.Second))

		if audit != nil {
			audit.Email = emailForAudit
			audit.UserID = user.ID.String()
			audit.Outcome = gratiamiddleware.RegisterOutcomeSuccess
		}

		w.Header().Set("Content-Type", "application/json")
		resp := buildAuthResponse(r, user, accessToken, refreshToken)
		if apiKey != "" {
			_ = json.NewEncoder(w).Encode(struct {
				AuthResponse
				APIKey string `json:"api_key,omitempty"`
			}{resp, apiKey})
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	}
}

// LoginHandler autentica un usuario existente.
func LoginHandler(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// El middleware LoginAuditLogger inyecta el slot de auditoría en el
		// contexto. Aquí lo poblamos para que aparezca en el log.
		audit := gratiamiddleware.LoginAuditFromContext(r.Context())
		if audit == nil {
			audit = &gratiamiddleware.LoginAudit{}
		}
		defer func() {
			if queries == nil {
				return
			}
			outcome := audit.Outcome
			if outcome == "" {
				outcome = gratiamiddleware.LoginOutcomeInvalidBody
			}
			action := "auth.login.failed"
			if outcome == gratiamiddleware.LoginOutcomeSuccess {
				action = "auth.login.succeeded"
			}
			detail := map[string]interface{}{"outcome": outcome}
			if e := strings.ToLower(strings.TrimSpace(audit.Email)); e != "" {
				detail["email_sha256"] = platformaudit.SHA256Hex(e)
			}
			platformaudit.Record(r.Context(), queries, platformaudit.Event{
				Action:       action,
				ResourceType: "user",
				ResourceID:   audit.UserID,
				Detail:       detail,
				SkipOutbound: outcome != gratiamiddleware.LoginOutcomeSuccess,
			})
		}()
		var emailForAudit string

		var req AuthRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.Outcome = gratiamiddleware.LoginOutcomeInvalidBody
			}
			webhooks.EmitAuthLoginFailed(r.Context(), gratiamiddleware.LoginOutcomeInvalidBody, "")
			alerts.MaybeLoginFailed(r.Context(), db.New(db.Pool), gratiamiddleware.LoginOutcomeInvalidBody, "")
			httpx.WriteError(w, http.StatusBadRequest, "Invalid request")
			return
		}
		emailForAudit = req.Email

		if req.Email == "" || req.Password == "" {
			if audit != nil {
				audit.Email = emailForAudit
				audit.Outcome = gratiamiddleware.LoginOutcomeMissingCredentials
			}
			webhooks.EmitAuthLoginFailed(r.Context(), gratiamiddleware.LoginOutcomeMissingCredentials, "")
			alerts.MaybeLoginFailed(r.Context(), db.New(db.Pool), gratiamiddleware.LoginOutcomeMissingCredentials, "")
			httpx.WriteError(w, http.StatusBadRequest, "Email and password required")
			return
		}

		// Buscar usuario por email
		user, err := queries.GetUserByEmail(r.Context(), req.Email)
		if err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.Outcome = gratiamiddleware.LoginOutcomeUserNotFound
			}
			webhooks.EmitAuthLoginFailed(r.Context(), gratiamiddleware.LoginOutcomeUserNotFound, "")
			alerts.MaybeLoginFailed(r.Context(), db.New(db.Pool), gratiamiddleware.LoginOutcomeUserNotFound, "")
			httpx.WriteError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}

		// Verificar password
		valid, err := auth.VerifyPassword(req.Password, user.PasswordHash)
		if err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.UserID = user.ID.String()
				audit.Outcome = gratiamiddleware.LoginOutcomeHashError
			}
			webhooks.EmitAuthLoginFailed(r.Context(), gratiamiddleware.LoginOutcomeHashError, user.ID.String())
			alerts.MaybeLoginFailed(r.Context(), db.New(db.Pool), gratiamiddleware.LoginOutcomeHashError, user.ID.String())
			httpx.WriteError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		if !valid {
			if audit != nil {
				audit.Email = emailForAudit
				audit.UserID = user.ID.String()
				audit.Outcome = gratiamiddleware.LoginOutcomeInvalidPassword
			}
			webhooks.EmitAuthLoginFailed(r.Context(), gratiamiddleware.LoginOutcomeInvalidPassword, user.ID.String())
			alerts.MaybeLoginFailed(r.Context(), db.New(db.Pool), gratiamiddleware.LoginOutcomeInvalidPassword, user.ID.String())
			httpx.WriteError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		if auth.ProductionEnv() && strings.EqualFold(strings.TrimSpace(user.Email), "root") && req.Password == "root" {
			if audit != nil {
				audit.Email = emailForAudit
				audit.UserID = user.ID.String()
				audit.Outcome = gratiamiddleware.LoginOutcomeInvalidPassword
			}
			httpx.WriteError(w, http.StatusForbidden, "default admin password is disabled when APP_ENV=production")
			return
		}
		// M2: disabled accounts must not receive a JWT (middleware already
		// rejects them on subsequent requests; login must match).
		if !user.Enabled {
			if audit != nil {
				audit.Email = emailForAudit
				audit.UserID = user.ID.String()
				audit.Outcome = gratiamiddleware.LoginOutcomeUserDisabled
			}
			webhooks.EmitAuthLoginFailed(r.Context(), gratiamiddleware.LoginOutcomeUserDisabled, user.ID.String())
			alerts.MaybeLoginFailed(r.Context(), db.New(db.Pool), gratiamiddleware.LoginOutcomeUserDisabled, user.ID.String())
			httpx.WriteError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}

		needsRehash, err := auth.PasswordNeedsRehash(user.PasswordHash)
		if err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.UserID = user.ID.String()
				audit.Outcome = gratiamiddleware.LoginOutcomeHashError
			}
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to update password hash")
			return
		}
		if needsRehash {
			updatedHash, err := auth.HashPassword(req.Password)
			if err != nil {
				if audit != nil {
					audit.Email = emailForAudit
					audit.UserID = user.ID.String()
					audit.Outcome = gratiamiddleware.LoginOutcomeHashError
				}
				httpx.WriteError(w, http.StatusInternalServerError, "Failed to update password hash")
				return
			}
			updated, err := updatePasswordHashIfCurrent(r.Context(), user.ID, user.PasswordHash, updatedHash)
			if err != nil {
				if audit != nil {
					audit.Email = emailForAudit
					audit.UserID = user.ID.String()
					audit.Outcome = gratiamiddleware.LoginOutcomeHashError
				}
				httpx.WriteError(w, http.StatusInternalServerError, "Failed to update password hash")
				return
			}
			if !updated {
				if audit != nil {
					audit.Email = emailForAudit
					audit.UserID = user.ID.String()
					audit.Outcome = gratiamiddleware.LoginOutcomeInvalidPassword
				}
				httpx.WriteError(w, http.StatusUnauthorized, "Invalid credentials")
				return
			}
			user.PasswordHash = updatedHash
		}
		user.PasswordHash = ""

		// Generar tokens
		accessToken, err := tokenSvc.GenerateToken(user.ID, user.Email, user.Role, accessTokenTTL)
		if err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.UserID = user.ID.String()
				audit.Outcome = gratiamiddleware.LoginOutcomeTokenError
			}
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to generate token")
			return
		}

		refreshToken, err := tokenSvc.GenerateRefreshToken(user.ID, user.Email, user.Role)
		if err != nil {
			if audit != nil {
				audit.Email = emailForAudit
				audit.UserID = user.ID.String()
				audit.Outcome = gratiamiddleware.LoginOutcomeTokenError
			}
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to generate refresh token")
			return
		}

		// Set cookie
		auth.SetAuthCookie(w, r, accessToken, int(accessTokenTTL/time.Second))

		if audit != nil {
			audit.Email = emailForAudit
			audit.UserID = user.ID.String()
			audit.Outcome = gratiamiddleware.LoginOutcomeSuccess
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(buildAuthResponse(r, user, accessToken, refreshToken))
	}
}

// LogoutHandler limpia la cookie de auth.
func LogoutHandler(w http.ResponseWriter, r *http.Request) {
	audit := gratiamiddleware.LoginAuditFromContext(r.Context())
	if audit != nil {
		// Si hay user autenticado, registramos su id. Si no, dejamos
		// el slot vacío y el middleware usará el outcome por defecto
		// (LogoutOutcomeUnauthenticated).
		if uid, err := auth.CurrentUserID(r.Context()); err == nil {
			audit.UserID = uid
			audit.Outcome = gratiamiddleware.LogoutOutcomeSuccess
		} else {
			audit.Outcome = gratiamiddleware.LogoutOutcomeUnauthenticated
		}
	}
	auth.ClearAuthCookie(w, r)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Logged out"})
}

// RefreshRequest is the body for POST /api/v1/auth/refresh.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// RefreshHandler exchanges a refresh JWT for a new access (+ refresh) pair.
func RefreshHandler(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req RefreshRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.RefreshToken) == "" {
			httpx.WriteError(w, http.StatusBadRequest, "refresh_token required")
			return
		}
		claims, err := tokenSvc.ParseRefreshToken(strings.TrimSpace(req.RefreshToken))
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid refresh token")
			return
		}
		userID, err := uuid.Parse(claims.Subject)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid refresh token")
			return
		}
		user, err := queries.GetUserByID(r.Context(), userID)
		if err != nil || !user.Enabled {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid refresh token")
			return
		}
		user.PasswordHash = ""

		accessToken, err := tokenSvc.GenerateToken(user.ID, user.Email, user.Role, accessTokenTTL)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to generate token")
			return
		}
		refreshToken, err := tokenSvc.GenerateRefreshToken(user.ID, user.Email, user.Role)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to generate refresh token")
			return
		}

		auth.SetAuthCookie(w, r, accessToken, int(accessTokenTTL/time.Second))
		// Always return tokens in body for refresh (CLI / SPA clients).
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(AuthResponse{
			User:         user,
			AccessToken:  accessToken,
			RefreshToken: refreshToken,
		})
	}
}

// RegenerateMyAPIKeyHandler invalida las claves activas del usuario y crea una nueva por defecto.
// Devuelve la nueva clave en texto plano (unica vez visible).
func RegenerateMyAPIKeyHandler(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		id, err := uuid.Parse(userID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "Invalid user ID")
			return
		}
		plain, err := auth.RegenerateUserAPIKey(r.Context(), queries, id)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to regenerate API key")
			return
		}
		webhooks.EmitUserAPIKeyRotated(r.Context(), id)
		alerts.MaybeAPIKeyRotated(r.Context(), db.New(db.Pool), id)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"api_key": plain})
	}
}

// MeHandler devuelve el usuario actual.
func MeHandler(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}

		id, err := uuid.Parse(userID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "Invalid user ID")
			return
		}

		user, err := queries.GetUserByID(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "User not found")
			return
		}

		// No devolver password hash
		user.PasswordHash = ""

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(meAPIResponse(r.Context(), queries, user))
	}
}
