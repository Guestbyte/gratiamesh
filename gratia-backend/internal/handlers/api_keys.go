package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var validAPIKeyScopes = map[string]bool{
	"dp:read":       true,
	"dp:write":      true,
	"glossary:read": true,
	"mcp":           true,
}

// ListMyAPIKeys GET /api/v1/auth/api-keys
func ListMyAPIKeys(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uidStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	uid, err := uuid.Parse(uidStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	rows, err := db.Pool.Query(ctx,
		"SELECT id, name, enabled, scopes, allowed_dp_ids, last_used_at, created_at, expires_at FROM gratia.api_keys WHERE user_id = $1 ORDER BY created_at DESC",
		uid,
	)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/api-keys-list", err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var (
			id         uuid.UUID
			name       *string
			enabled    bool
			scopes     []string
			dpIDs      []uuid.UUID
			lastUsedAt *time.Time
			createdAt  time.Time
			expiresAt  *time.Time
		)
		if err := rows.Scan(&id, &name, &enabled, &scopes, &dpIDs, &lastUsedAt, &createdAt, &expiresAt); err != nil {
			continue
		}
		items = append(items, map[string]any{
			"id":             id.String(),
			"name":           name,
			"enabled":        enabled,
			"scopes":         scopes,
			"allowed_dp_ids": dpIDs,
			"last_used_at":   lastUsedAt,
			"created_at":     createdAt,
			"expires_at":     expiresAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

// CreateMyAPIKey POST /api/v1/auth/api-keys
func CreateMyAPIKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uidStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	uid, err := uuid.Parse(uidStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	var req struct {
		Name         string   `json:"name"`
		Scopes       []string `json:"scopes"`
		AllowedDPIDs []string `json:"allowed_dp_ids"`
		ExpiresAt    *string  `json:"expires_at"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "scoped-key"
	}
	if len(name) > 100 {
		name = name[:100]
	}

	var scopes []string
	if req.Scopes != nil {
		scopes = make([]string, 0, len(req.Scopes))
		for _, s := range req.Scopes {
			st := strings.TrimSpace(s)
			if !validAPIKeyScopes[st] {
				httpx.WriteError(w, http.StatusBadRequest, "invalid scope: "+st)
				return
			}
			scopes = append(scopes, st)
		}
	}
	var dpIDs []uuid.UUID
	if req.AllowedDPIDs != nil {
		dpIDs = make([]uuid.UUID, 0, len(req.AllowedDPIDs))
		for _, raw := range req.AllowedDPIDs {
			parsed, perr := uuid.Parse(strings.TrimSpace(raw))
			if perr != nil {
				httpx.WriteError(w, http.StatusBadRequest, "invalid allowed_dp_id: "+raw)
				return
			}
			dpIDs = append(dpIDs, parsed)
		}
	}
	var exp *time.Time
	if req.ExpiresAt != nil && strings.TrimSpace(*req.ExpiresAt) != "" {
		t, perr := time.Parse(time.RFC3339, strings.TrimSpace(*req.ExpiresAt))
		if perr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "expires_at must be RFC3339")
			return
		}
		if !t.After(time.Now()) {
			httpx.WriteError(w, http.StatusBadRequest, "expires_at must be in the future")
			return
		}
		exp = &t
	}

	plain, hash, err := auth.GenerateUserAPIKey()
	if err != nil {
		httpx.WriteInternalError(w, "handlers/api-keys-create", err)
		return
	}
	var keyID uuid.UUID
	err = db.Pool.QueryRow(ctx,
		"INSERT INTO gratia.api_keys (user_id, key_hash, name, enabled, scopes, allowed_dp_ids, expires_at) VALUES ($1, $2, $3, true, $4, $5, $6) RETURNING id",
		uid, hash, name, scopes, dpIDs, exp,
	).Scan(&keyID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/api-keys-create", err)
		return
	}
	audit.Record(ctx, db.New(db.Pool), audit.Event{
		Action: "api_key.create", ResourceType: "api_key",
		ResourceID: keyID.String(), Summary: "created scoped api key",
		Detail: map[string]any{"name": name, "scopes": scopes, "dp_restricted": len(dpIDs) > 0},
	})
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"id":             keyID.String(),
		"name":           name,
		"api_key":        plain,
		"scopes":         scopes,
		"allowed_dp_ids": dpIDs,
		"expires_at":     exp,
	})
}

// RevokeMyAPIKey DELETE /api/v1/auth/api-keys/{id}
func RevokeMyAPIKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uidStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	uid, err := uuid.Parse(uidStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	keyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid key id")
		return
	}
	tag, err := db.Pool.Exec(ctx,
		"UPDATE gratia.api_keys SET enabled = false WHERE id = $1 AND user_id = $2",
		keyID, uid,
	)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/api-keys-revoke", err)
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	auth.InvalidateAPIKeyCache()
	audit.Record(ctx, db.New(db.Pool), audit.Event{
		Action: "api_key.revoke", ResourceType: "api_key",
		ResourceID: keyID.String(), Summary: "revoked api key",
	})
	w.WriteHeader(http.StatusNoContent)
}
