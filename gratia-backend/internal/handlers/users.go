package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/alerts"
	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/rbac"
	"gratia/internal/webhooks"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type userAPI struct {
	ID               uuid.UUID          `json:"id"`
	Email            string             `json:"email"`
	Name             string             `json:"name"`
	Role             string             `json:"role"`
	Roles            []string           `json:"roles,omitempty"`
	Enabled          bool               `json:"enabled"`
	AuthMethod       string             `json:"authMethod,omitempty"`
	HasPassword      bool               `json:"hasPassword"`
	CreatedAt        pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt        pgtype.Timestamptz `json:"updatedAt"`
	TokenQuota       any                `json:"tokenQuota,omitempty"`
	HasAPIKey        bool               `json:"has_api_key,omitempty"`
	LastAPIKeyUsedAt pgtype.Timestamptz `json:"last_api_key_used_at,omitempty"`
}

func newUserAPI(u db.GratiaUser, hasAPIKey bool, lastAPIKeyUsedAt pgtype.Timestamptz) userAPI {
	return userAPI{
		ID:               u.ID,
		Email:            u.Email,
		Name:             u.Name,
		Role:             u.Role,
		Enabled:          u.Enabled,
		AuthMethod:       u.AuthMethod,
		HasPassword:      strings.TrimSpace(u.PasswordHash) != "",
		CreatedAt:        u.CreatedAt,
		UpdatedAt:        u.UpdatedAt,
		TokenQuota:       tokenQuotaAPI(u.TokenQuota),
		HasAPIKey:        hasAPIKey,
		LastAPIKeyUsedAt: lastAPIKeyUsedAt,
	}
}

func attachUserRoles(ctx context.Context, q *db.Queries, u *userAPI) {
	names, err := q.ListEffectiveRoleNames(ctx, u.ID)
	if err != nil || names == nil {
		u.Roles = []string{}
		return
	}
	u.Roles = names
}

func ListUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	users, err := queries.ListUsers(ctx, db.ListUsersParams{
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}

	out := make([]userAPI, 0, len(users))
	for i := range users {
		n, err := queries.CountAPIKeysByUser(ctx, users[i].ID)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/users", err)
			return
		}
		lastUsed, err := queries.LastAPIKeyUsedAtByUser(ctx, users[i].ID)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/users", err)
			return
		}
		api := newUserAPI(users[i], n > 0, lastUsed)
		attachUserRoles(ctx, queries, &api)
		out = append(out, api)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// CreateUser crea un usuario (admin) y devuelve la API key por defecto una sola vez.
func CreateUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	actor, ok := requireAdmin(w, r, queries)
	if !ok {
		return
	}

	var req struct {
		Email     string   `json:"email"`
		Password  string   `json:"password"`
		Name      string   `json:"name"`
		Role      string   `json:"role"`
		RoleNames []string `json:"roleNames"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Email == "" || req.Password == "" {
		httpx.WriteError(w, http.StatusBadRequest, "email and password required")
		return
	}
	role := req.Role
	if role != "admin" {
		role = "user"
	}
	if req.Name == "" {
		req.Name = req.Email
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        req.Email,
		Name:         req.Name,
		PasswordHash: hash,
		Role:         role,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, "user already exists")
		return
	}

	roleNames := req.RoleNames
	if len(roleNames) == 0 {
		if role == "admin" {
			roleNames = []string{rbac.RoleAdmin}
		} else {
			roleNames = []string{rbac.RoleOperator}
		}
	}
	for _, rn := range roleNames {
		rr, err := queries.GetRoleByName(ctx, rn)
		if err != nil {
			continue
		}
		_ = queries.AssignUserRole(ctx, db.AssignUserRoleParams{
			UserID: user.ID,
			RoleID: rr.ID,
		})
	}
	_ = rbac.Shared(queries).SyncLegacyRole(ctx, user.ID)

	apiKey, err := auth.CreateDefaultAPIKeyForUser(ctx, queries, user.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	user.PasswordHash = ""
	api := newUserAPI(user, true, pgtype.Timestamptz{})
	attachUserRoles(ctx, queries, &api)

	audit.Record(ctx, queries, audit.Event{
		Action:       "user.create",
		ResourceType: "user",
		ResourceID:   user.ID.String(),
		ResourceName: user.Email,
		Summary:      "created user " + user.Email,
		Detail: map[string]any{
			"role":       role,
			"role_names": roleNames,
			"actor":      actor.Email,
		},
	})
	alerts.MaybeUserCreated(ctx, queries, user.ID, user.Email)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"user":    api,
		"api_key": apiKey,
	})
}

func GetUser(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	user, err := queries.GetUserByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	user.PasswordHash = ""
	n, err := queries.CountAPIKeysByUser(ctx, user.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	lastUsed, err := queries.LastAPIKeyUsedAtByUser(ctx, user.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	api := newUserAPI(user, n > 0, lastUsed)
	attachUserRoles(ctx, queries, &api)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(api)
}

func UpdateUser(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req struct {
		Name       string        `json:"name"`
		Role       string        `json:"role"`
		Enabled    bool          `json:"enabled"`
		TokenQuota OptionalQuota `json:"token_quota"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	existing, err := queries.GetUserByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	settings, _ := queries.GetAppSettings(ctx)
	tq := existing.TokenQuota
	if req.TokenQuota.Set {
		tq, err = encodeTokenQuotaForStore(req.TokenQuota.Raw, settings.TokenQuotaTimezone)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	user, err := queries.UpdateUser(ctx, db.UpdateUserParams{
		ID:         id,
		Name:       req.Name,
		Role:       req.Role,
		Enabled:    req.Enabled,
		TokenQuota: tq,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	if existing.Enabled && !user.Enabled {
		auth.InvalidateAPIKeyCache()
		if sponsors, serr := userSponsorsAgents(ctx, id); serr == nil && sponsors {
			orphanSponsoredAgents(ctx, queries, id)
		}
	}

	user.PasswordHash = ""
	n, err := queries.CountAPIKeysByUser(ctx, user.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	lastUsed, err := queries.LastAPIKeyUsedAtByUser(ctx, user.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	api := newUserAPI(user, n > 0, lastUsed)
	attachUserRoles(ctx, queries, &api)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(api)
}

func RegenerateUserAPIKey(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	if _, err := queries.GetUserByID(ctx, id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	apiKey, err := auth.RegenerateUserAPIKey(ctx, queries, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	webhooks.EmitUserAPIKeyRotated(ctx, id)
	alerts.MaybeAPIKeyRotated(ctx, db.New(db.Pool), id)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"api_key": apiKey})
}

func DeleteUser(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	sponsors, err := userSponsorsAgents(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	if sponsors {
		httpx.WriteError(w, http.StatusConflict, "transfer this person's agents before deleting the account")
		return
	}
	keys, err := queries.ListUserStorageKeys(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	if err := queries.DeleteUser(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	jobs.DeleteUserObjects(ctx, keys)

	w.WriteHeader(http.StatusNoContent)
}
