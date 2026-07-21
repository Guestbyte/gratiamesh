package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type userListItem struct {
	db.GratiaUser
	HasAPIKey bool `json:"has_api_key"`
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

	out := make([]userListItem, 0, len(users))
	for i := range users {
		users[i].PasswordHash = ""
		n, err := queries.CountAPIKeysByUser(ctx, users[i].ID)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/users", err)
			return
		}
		out = append(out, userListItem{GratiaUser: users[i], HasAPIKey: n > 0})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// CreateUser crea un usuario (admin) y devuelve la API key por defecto una sola vez.
func CreateUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
		Role     string `json:"role"`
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

	apiKey, err := auth.CreateDefaultAPIKeyForUser(ctx, queries, user.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}
	user.PasswordHash = ""

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"user":    user,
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
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(user)
}

func UpdateUser(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req struct {
		Name    string `json:"name"`
		Role    string `json:"role"`
		Enabled bool   `json:"enabled"`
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

	user, err := queries.UpdateUser(ctx, db.UpdateUserParams{
		ID:      id,
		Name:    req.Name,
		Role:    req.Role,
		Enabled: req.Enabled,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}

	user.PasswordHash = ""
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(user)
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

	if err := queries.DeleteUser(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/users", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
