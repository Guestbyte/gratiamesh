package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
)

func init() {
	register("users.get", actionGetUser)
	register("users.create", actionCreateUser)
	register("users.update", actionUpdateUser)
	register("users.delete", actionDeleteUser)
}

func actionGetUser(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	user, err := resolveUser(ctx, queries, params.ID, params.Email)
	if err != nil {
		return "", err
	}
	return encodeJSON(userSummary(ctx, queries, user))
}

func actionCreateUser(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
		Role     string `json:"role"`
		Confirm  bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "users.create"); err != nil {
		return "", err
	}
	email := strings.TrimSpace(params.Email)
	password := params.Password
	if email == "" || password == "" {
		return "", fmt.Errorf("email and password are required")
	}
	role := strings.TrimSpace(params.Role)
	if role != "admin" {
		role = "user"
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		name = email
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        email,
		Name:         name,
		PasswordHash: hash,
		Role:         role,
	})
	if err != nil {
		return "", fmt.Errorf("create user: %w", err)
	}
	apiKey, err := auth.CreateDefaultAPIKeyForUser(ctx, queries, user.ID)
	if err != nil {
		return "", fmt.Errorf("create api key: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "user",
		ResourceID: user.ID.String(), ResourceName: user.Email,
		Summary: "created user via platform assistant",
	})
	out := userSummary(ctx, queries, user)
	out["apiKey"] = apiKey // shown once
	return encodeJSON(map[string]interface{}{"created": true, "user": out})
}

func actionUpdateUser(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID         string       `json:"id"`
		Email      string       `json:"email"`
		Name       *string      `json:"name"`
		Role       *string      `json:"role"`
		Enabled    *bool        `json:"enabled"`
		Password   *string      `json:"password"`
		TokenQuota optionalJSON `json:"token_quota"`
		Confirm    bool         `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "users.update"); err != nil {
		return "", err
	}
	existing, err := resolveUser(ctx, queries, params.ID, params.Email)
	if err != nil {
		return "", err
	}
	name := existing.Name
	if params.Name != nil {
		n := strings.TrimSpace(*params.Name)
		if n == "" {
			return "", fmt.Errorf("name cannot be empty")
		}
		name = n
	}
	role := existing.Role
	if params.Role != nil {
		r := strings.TrimSpace(*params.Role)
		if r != "admin" && r != "user" {
			return "", fmt.Errorf("role must be admin or user")
		}
		role = r
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	tokenQuota, err := applyOptionalTokenQuota(existing.TokenQuota, params.TokenQuota, tokenQuotaFallbackTZ(ctx, queries))
	if err != nil {
		return "", fmt.Errorf("token_quota: %w", err)
	}
	updated, err := queries.UpdateUser(ctx, db.UpdateUserParams{
		ID:         existing.ID,
		Name:       name,
		Role:       role,
		Enabled:    enabled,
		TokenQuota: tokenQuota,
	})
	if err != nil {
		return "", fmt.Errorf("update user: %w", err)
	}
	if params.Password != nil && *params.Password != "" {
		hash, herr := auth.HashPassword(*params.Password)
		if herr != nil {
			return "", fmt.Errorf("hash password: %w", herr)
		}
		if err := queries.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
			ID:           existing.ID,
			PasswordHash: hash,
		}); err != nil {
			return "", fmt.Errorf("update password: %w", err)
		}
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "user",
		ResourceID: updated.ID.String(), ResourceName: updated.Email,
		Summary: "updated user via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "user": userSummary(ctx, queries, updated)})
}

func actionDeleteUser(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Email   string `json:"email"`
		Force   bool   `json:"force"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "users.delete"); err != nil {
		return "", err
	}
	existing, err := resolveUser(ctx, queries, params.ID, params.Email)
	if err != nil {
		return "", err
	}
	if uid, uerr := auth.CurrentUserID(ctx); uerr == nil && uid == existing.ID.String() && !params.Force {
		return "", fmt.Errorf("refusing to delete the current session user without force=true")
	}
	if strings.EqualFold(existing.Email, "root") && !params.Force {
		return "", fmt.Errorf("refusing to delete seed user root without force=true")
	}
	if err := queries.DeleteUser(ctx, existing.ID); err != nil {
		return "", fmt.Errorf("delete user: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "user",
		ResourceID: existing.ID.String(), ResourceName: existing.Email,
		Summary: "deleted user via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"deleted": true,
		"id":      existing.ID.String(),
		"email":   existing.Email,
	})
}

func userSummary(ctx context.Context, queries *db.Queries, u db.GratiaUser) map[string]interface{} {
	out := map[string]interface{}{
		"id":      u.ID.String(),
		"email":   u.Email,
		"name":    u.Name,
		"role":    u.Role,
		"enabled": u.Enabled,
	}
	if n, err := queries.CountAPIKeysByUser(ctx, u.ID); err == nil {
		out["hasApiKey"] = n > 0
	}
	if q := jsonBlobAPI(u.TokenQuota); q != nil {
		out["tokenQuota"] = q
	}
	if u.UpdatedAt.Valid {
		out["updatedAt"] = u.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}
