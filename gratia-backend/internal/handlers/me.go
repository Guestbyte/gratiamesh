package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/rbac"

	"github.com/google/uuid"
)

// MeProfilePatch lets the authenticated user update their own display name,
// password and chat preferences. Preferences is a JSON object whose keys are
// validated/whitelisted.
type MeProfilePatch struct {
	Name        *string         `json:"name,omitempty"`
	Password    *string         `json:"password,omitempty"`
	Preferences *map[string]any `json:"preferences,omitempty"`
}

// currentUser loads the authenticated user or writes a 401/404 response.
func currentUser(w http.ResponseWriter, r *http.Request, queries *db.Queries) (db.GratiaUser, bool) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return db.GratiaUser{}, false
	}
	id, err := uuid.Parse(userID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user")
		return db.GratiaUser{}, false
	}
	user, err := queries.GetUserByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return db.GratiaUser{}, false
	}
	return user, true
}

// allowedPreferenceKeys are the only keys permitted in users.preferences.
// Any other key is rejected to avoid arbitrary blobs growing the row.
var allowedPreferenceKeys = map[string]bool{
	"theme":              true,
	"locale":             true,
	"default_agent_id":   true,
	"favorite_agent_ids": true,
	"favorite_llm_ids":   true,
}

const maxFavoriteIDs = 20

// PatchCurrentUser updates the authenticated user's own profile and
// preferences (self-service, PLAN_END_USER_CHAT P1). Not admin-gated: the
// user can only touch their own row.
func PatchCurrentUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	user, ok := currentUser(w, r, queries)
	if !ok {
		return
	}

	var patch MeProfilePatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	name := user.Name
	if patch.Name != nil {
		name = strings.TrimSpace(*patch.Name)
		if name == "" {
			name = user.Email
		}
		if len(name) > 255 {
			name = name[:255]
		}
	}

	var prefs []byte
	if patch.Preferences != nil {
		existing := map[string]any{}
		if len(user.Preferences) > 0 {
			_ = json.Unmarshal(user.Preferences, &existing)
		}
		for k, v := range *patch.Preferences {
			if !allowedPreferenceKeys[k] {
				continue
			}
			if k == "theme" {
				s, _ := v.(string)
				if s != "dark" && s != "light" {
					continue
				}
				existing[k] = s
				continue
			}
			if k == "locale" {
				s, _ := v.(string)
				s = strings.ToLower(strings.TrimSpace(s))
				if s != "en" && s != "es" {
					continue
				}
				existing[k] = s
				continue
			}
			if k == "default_agent_id" {
				s, _ := v.(string)
				if s == "" {
					existing[k] = nil
					continue
				}
				if _, err := uuid.Parse(s); err == nil {
					existing[k] = s
				}
				continue
			}
			if k == "favorite_agent_ids" || k == "favorite_llm_ids" {
				ids := normalizeFavoriteUUIDList(v, maxFavoriteIDs)
				existing[k] = ids
				continue
			}
		}
		prefs, _ = json.Marshal(existing)
	}

	// Persist password separately so a failed PATCH doesn't leave the account
	// half-modified; order password last so prefs/name persist even if the
	// password hash fails.
	if patch.Password != nil && strings.TrimSpace(*patch.Password) != "" {
		hash, err := auth.HashPassword(*patch.Password)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to hash password")
			return
		}
		if err := queries.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
			ID:           user.ID,
			PasswordHash: hash,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/me", err)
			return
		}
		_ = auth.BumpUserTokenVersion(ctx, user.ID)
	}

	if prefs != nil {
		if _, err := queries.UpdateUserPreferences(ctx, db.UpdateUserPreferencesParams{
			ID:          user.ID,
			Preferences: prefs,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/me", err)
			return
		}
		user.Preferences = prefs
	}

	user.Name = name
	user.PasswordHash = ""
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(meAPIResponse(ctx, queries, user))
}

// userAPIFromUser maps a GratiaUser to the public shape used by /users/me.
func userAPIFromUser(u db.GratiaUser) map[string]any {
	prefs := map[string]any{}
	if len(u.Preferences) > 0 {
		if err := json.Unmarshal(u.Preferences, &prefs); err != nil {
			prefs = map[string]any{}
		}
	}
	return map[string]any{
		"id":          u.ID,
		"email":       u.Email,
		"name":        u.Name,
		"role":        u.Role,
		"enabled":     u.Enabled,
		"authMethod":  u.AuthMethod,
		"createdAt":   u.CreatedAt,
		"updatedAt":   u.UpdatedAt,
		"preferences": prefs,
	}
}

// meAPIResponse adds effective permissions, role names (direct ∪ group) and groups (P1).
func meAPIResponse(ctx context.Context, queries *db.Queries, u db.GratiaUser) map[string]any {
	out := userAPIFromUser(u)
	perms, err := rbac.Shared(queries).ListEffective(ctx, u.ID)
	if err != nil {
		perms = []string{}
	}
	out["permissions"] = perms
	// Compat: derived from permissions, never trust users.role column for authz (P2).
	out["role"] = rbac.LegacyRoleFromPermissions(perms)

	names, err := queries.ListEffectiveRoleNames(ctx, u.ID)
	if err != nil || names == nil {
		names = []string{}
	}
	out["roles"] = names

	groups, err := queries.ListGroupsForUser(ctx, u.ID)
	gOut := make([]map[string]any, 0, len(groups))
	if err == nil {
		for _, g := range groups {
			gOut = append(gOut, map[string]any{
				"id":          g.ID,
				"name":        g.Name,
				"description": g.Description,
			})
		}
	}
	out["groups"] = gOut
	out["setup_required"] = false
	for _, p := range perms {
		if p == "settings.manage" {
			if st, serr := queries.GetSetupState(ctx); serr == nil && !st.SetupCompletedAt.Valid {
				out["setup_required"] = true
			}
			break
		}
	}
	if scopes, ok := auth.TokenScopes(ctx); ok {
		out["scopes"] = scopes
	}
	if cid := auth.OAuthClientID(ctx); cid != "" {
		out["client_id"] = cid
	}
	return out
}
