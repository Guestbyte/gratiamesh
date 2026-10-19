package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/oidc"
	"gratia/internal/webhooks"

	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type oidcProviderRequest struct {
	Name                string   `json:"name"`
	Issuer              string   `json:"issuer"`
	ClientID            string   `json:"client_id"`
	ClientSecret        string   `json:"client_secret"`
	Scopes              string   `json:"scopes"`
	Enabled             bool     `json:"enabled"`
	EmailClaim          string   `json:"email_claim"`
	NameClaim           string   `json:"name_claim"`
	GroupsClaim         string   `json:"groups_claim"`
	JITEnabled          bool     `json:"jit_enabled"`
	DefaultRole         string   `json:"default_role"`
	AllowedEmailDomains []string `json:"allowed_email_domains"`
	GroupSyncMode       string   `json:"group_sync_mode"`
}

// ListOIDCProvidersAdmin returns configured IdPs without the client secret.
func ListOIDCProvidersAdmin(w http.ResponseWriter, r *http.Request) {
	rows, err := db.New(db.Pool).ListOIDCProviders(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oidc", err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, oidcProviderJSON(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// CreateOIDCProvider stores an IdP. The secret is encrypted and never returned.
func CreateOIDCProvider(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeOIDCProvider(w, r)
	if !ok {
		return
	}
	secret, err := sealSecret(req.ClientSecret)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	row, err := queries.InsertOIDCProvider(ctx, db.InsertOIDCProviderParams{
		Name:                req.Name,
		Issuer:              oidc.NormalizeIssuer(req.Issuer),
		ClientID:            req.ClientID,
		ClientSecretEnc:     secret,
		Scopes:              req.Scopes,
		Enabled:             req.Enabled,
		EmailClaim:          req.EmailClaim,
		NameClaim:           req.NameClaim,
		GroupsClaim:         req.GroupsClaim,
		JitEnabled:          req.JITEnabled,
		DefaultRole:         req.DefaultRole,
		AllowedEmailDomains: req.AllowedEmailDomains,
		GroupSyncMode:       req.GroupSyncMode,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/oidc", err)
		return
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "oidc_provider",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "identity provider created",
	})
	httpx.WriteJSON(w, http.StatusCreated, oidcProviderJSON(row))
}

// UpdateOIDCProvider replaces IdP settings. A blank secret keeps the stored one.
func UpdateOIDCProvider(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	req, ok := decodeOIDCProvider(w, r)
	if !ok {
		return
	}
	var secret []byte
	if strings.TrimSpace(req.ClientSecret) != "" {
		secret, err = sealSecret(req.ClientSecret)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	row, err := queries.UpdateOIDCProvider(ctx, db.UpdateOIDCProviderParams{
		ID:                  id,
		Name:                req.Name,
		Issuer:              oidc.NormalizeIssuer(req.Issuer),
		ClientID:            req.ClientID,
		ClientSecretEnc:     secret,
		Scopes:              req.Scopes,
		Enabled:             req.Enabled,
		EmailClaim:          req.EmailClaim,
		NameClaim:           req.NameClaim,
		GroupsClaim:         req.GroupsClaim,
		JitEnabled:          req.JITEnabled,
		DefaultRole:         req.DefaultRole,
		AllowedEmailDomains: req.AllowedEmailDomains,
		GroupSyncMode:       req.GroupSyncMode,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/oidc", err)
		return
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "oidc_provider",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "identity provider updated",
	})
	httpx.WriteJSON(w, http.StatusOK, oidcProviderJSON(row))
}

// DeleteOIDCProvider removes an IdP. Existing user links stay.
func DeleteOIDCProvider(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	if err := queries.DeleteOIDCProvider(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/oidc", err)
		return
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "oidc_provider",
		ResourceID: id.String(), Summary: "identity provider deleted",
	})
	w.WriteHeader(http.StatusNoContent)
}

func decodeOIDCProvider(w http.ResponseWriter, r *http.Request) (oidcProviderRequest, bool) {
	var req oidcProviderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return req, false
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Issuer = oidc.NormalizeIssuer(req.Issuer)
	req.ClientID = strings.TrimSpace(req.ClientID)
	if req.Name == "" || req.ClientID == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name and client_id required")
		return req, false
	}
	if err := oidc.ValidateIssuer(req.Issuer); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return req, false
	}
	req.Scopes = strings.TrimSpace(req.Scopes)
	if req.Scopes == "" {
		req.Scopes = "openid email profile"
	}
	if !strings.Contains(req.Scopes, "openid") {
		req.Scopes = "openid " + req.Scopes
	}
	if req.EmailClaim == "" {
		req.EmailClaim = "email"
	}
	if req.NameClaim == "" {
		req.NameClaim = "name"
	}
	if req.GroupsClaim == "" {
		req.GroupsClaim = "groups"
	}
	if req.DefaultRole == "" {
		req.DefaultRole = "operator"
	}
	if req.GroupSyncMode == "" {
		req.GroupSyncMode = "off"
	}
	switch req.GroupSyncMode {
	case "off", "groups", "roles", "groups_and_roles":
	default:
		httpx.WriteError(w, http.StatusBadRequest, "invalid group_sync_mode")
		return req, false
	}
	domains := make([]string, 0, len(req.AllowedEmailDomains))
	for _, d := range req.AllowedEmailDomains {
		d = strings.TrimSpace(strings.ToLower(d))
		d = strings.TrimPrefix(d, "@")
		if d == "" || strings.Contains(d, " ") {
			continue
		}
		domains = append(domains, d)
	}
	req.AllowedEmailDomains = domains
	if req.Enabled && len(domains) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "allowed_email_domains required to enable")
		return req, false
	}
	return req, true
}

func sealSecret(plain string) ([]byte, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return nil, nil
	}
	enc, err := webhooks.EncryptSecret(plain)
	if err != nil {
		return nil, err
	}
	return enc, nil
}

func oidcProviderJSON(row db.GratiaOidcProvider) map[string]any {
	domains := row.AllowedEmailDomains
	if domains == nil {
		domains = []string{}
	}
	return map[string]any{
		"id":                  row.ID.String(),
		"name":                row.Name,
		"issuer":              row.Issuer,
		"clientId":            row.ClientID,
		"scopes":              row.Scopes,
		"enabled":             row.Enabled,
		"emailClaim":          row.EmailClaim,
		"nameClaim":           row.NameClaim,
		"groupsClaim":         row.GroupsClaim,
		"jitEnabled":          row.JitEnabled,
		"defaultRole":         row.DefaultRole,
		"allowedEmailDomains": domains,
		"groupSyncMode":       row.GroupSyncMode,
		"hasClientSecret":     len(row.ClientSecretEnc) > 0,
	}
}
