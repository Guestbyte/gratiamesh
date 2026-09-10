package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type createToolHTTPKeyReq struct {
	Name      string  `json:"name"`
	ExpiresAt *string `json:"expires_at,omitempty"` // RFC3339; omit = never
}

// ListToolHTTPKeys GET /api/v1/tools/{id}/http/keys
func ListToolHTTPKeys(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	ep, ok := loadToolHTTPEndpointForTool(w, r, q)
	if !ok {
		return
	}
	rows, err := q.ListToolHTTPKeysByEndpoint(r.Context(), ep.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_http_keys", err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, toolHTTPKeyPublic(row))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// CreateToolHTTPKey POST /api/v1/tools/{id}/http/keys — returns plaintext once.
func CreateToolHTTPKey(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	user, ok := requireAdmin(w, r, q)
	if !ok {
		return
	}
	ep, ok := loadToolHTTPEndpointForTool(w, r, q)
	if !ok {
		return
	}
	if !ep.Enabled {
		httpx.WriteError(w, http.StatusBadRequest, "enable HTTP access before creating keys")
		return
	}
	var req createToolHTTPKeyReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	var expires *time.Time
	if req.ExpiresAt != nil && strings.TrimSpace(*req.ExpiresAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.ExpiresAt))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "expires_at must be RFC3339")
			return
		}
		if !t.After(time.Now().UTC()) {
			httpx.WriteError(w, http.StatusBadRequest, "expires_at must be in the future")
			return
		}
		expires = &t
	}
	plain, prefix, hash, err := auth.GenerateToolHTTPKey()
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_http_keys", err)
		return
	}
	row, err := q.CreateToolHTTPKey(r.Context(), db.CreateToolHTTPKeyParams{
		EndpointID: ep.ID,
		Name:       name,
		KeyPrefix:  prefix,
		KeyHash:    hash,
		ExpiresAt:  auth.OptionalExpiresAt(expires),
		CreatedBy:  uuid.NullUUID{UUID: user.ID, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_http_keys", err)
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "create", ResourceType: "tool_http_key",
		ResourceID: row.ID.String(), ResourceName: name,
		Summary: "tool http key created",
	})
	pub := toolHTTPKeyPublic(row)
	pub["api_key"] = plain // show-once
	httpx.WriteJSON(w, http.StatusCreated, pub)
}

// RevokeToolHTTPKey DELETE /api/v1/tools/{id}/http/keys/{keyId}
func RevokeToolHTTPKey(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	ep, ok := loadToolHTTPEndpointForTool(w, r, q)
	if !ok {
		return
	}
	keyID, err := uuid.Parse(chi.URLParam(r, "keyId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid key id")
		return
	}
	row, err := q.RevokeToolHTTPKey(r.Context(), db.RevokeToolHTTPKeyParams{
		ID: keyID, EndpointID: ep.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_http_keys", err)
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "revoke", ResourceType: "tool_http_key",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "tool http key revoked",
	})
	httpx.WriteJSON(w, http.StatusOK, toolHTTPKeyPublic(row))
}

func loadToolHTTPEndpointForTool(w http.ResponseWriter, r *http.Request, q *db.Queries) (db.GratiaToolHTTPEndpoint, bool) {
	var zero db.GratiaToolHTTPEndpoint
	toolID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return zero, false
	}
	if _, err := q.GetToolByID(r.Context(), toolID); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return zero, false
	}
	ep, err := q.GetToolHTTPEndpointByToolID(r.Context(), toolID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusBadRequest, "HTTP endpoint not configured")
		return zero, false
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_http_keys", err)
		return zero, false
	}
	return ep, true
}

func toolHTTPKeyPublic(row db.GratiaToolHTTPKey) map[string]any {
	m := map[string]any{
		"id":          row.ID.String(),
		"endpoint_id": row.EndpointID.String(),
		"name":        row.Name,
		"key_prefix":  row.KeyPrefix,
		"created_at":  row.CreatedAt.Time.UTC().Format(time.RFC3339),
	}
	if row.ExpiresAt.Valid {
		m["expires_at"] = row.ExpiresAt.Time.UTC().Format(time.RFC3339)
	}
	if row.LastUsedAt.Valid {
		m["last_used_at"] = row.LastUsedAt.Time.UTC().Format(time.RFC3339)
	}
	if row.RevokedAt.Valid {
		m["revoked_at"] = row.RevokedAt.Time.UTC().Format(time.RFC3339)
	}
	if row.CreatedBy.Valid {
		m["created_by"] = row.CreatedBy.UUID.String()
	}
	return m
}
