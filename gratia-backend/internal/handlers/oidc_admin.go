package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"
	oidcauth "gratia/internal/oidc"
	"gratia/internal/webhooks"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type oidcProviderWrite struct {
	Name                 string   `json:"name"`
	DisplayName          string   `json:"display_name"`
	Issuer               string   `json:"issuer"`
	ClientID             string   `json:"client_id"`
	ClientSecret         string   `json:"client_secret"`
	RedirectURI          string   `json:"redirect_uri"`
	Scopes               string   `json:"scopes"`
	Enabled              bool     `json:"enabled"`
	IsDefault            bool     `json:"is_default"`
	SortOrder            int32    `json:"sort_order"`
	EmailDomains         []string `json:"email_domains"`
	EmailClaim           string   `json:"email_claim"`
	NameClaim            string   `json:"name_claim"`
	GroupsClaim          string   `json:"groups_claim"`
	JITEnabled           *bool    `json:"jit_enabled"`
	DefaultRole          string   `json:"default_role"`
	AllowedEmailDomains  []string `json:"allowed_email_domains"`
	RequireEmailVerified *bool    `json:"require_email_verified"`
	GroupSyncMode        string   `json:"group_sync_mode"`
	GroupPrefix          string   `json:"group_prefix"`
	Extra                any      `json:"extra"`
}

type oidcProviderAPI struct {
	ID                   uuid.UUID `json:"id"`
	Name                 string    `json:"name"`
	DisplayName          string    `json:"display_name"`
	Issuer               string    `json:"issuer"`
	ClientID             string    `json:"client_id"`
	HasClientSecret      bool      `json:"has_client_secret"`
	RedirectURI          string    `json:"redirect_uri"`
	Scopes               string    `json:"scopes"`
	Enabled              bool      `json:"enabled"`
	IsDefault            bool      `json:"is_default"`
	SortOrder            int32     `json:"sort_order"`
	EmailDomains         []string  `json:"email_domains"`
	EmailClaim           string    `json:"email_claim"`
	NameClaim            string    `json:"name_claim"`
	GroupsClaim          string    `json:"groups_claim"`
	JITEnabled           bool      `json:"jit_enabled"`
	DefaultRole          string    `json:"default_role"`
	AllowedEmailDomains  []string  `json:"allowed_email_domains"`
	RequireEmailVerified bool      `json:"require_email_verified"`
	GroupSyncMode        string    `json:"group_sync_mode"`
	GroupPrefix          string    `json:"group_prefix"`
	Extra                any       `json:"extra"`
}

func oidcProviderToAPI(p db.GratiaOIDCProvider) oidcProviderAPI {
	var extra any = map[string]any{}
	if len(p.Extra) > 0 {
		_ = json.Unmarshal(p.Extra, &extra)
	}
	return oidcProviderAPI{
		ID: p.ID, Name: p.Name, DisplayName: p.DisplayName, Issuer: p.Issuer, ClientID: p.ClientID,
		HasClientSecret: len(p.ClientSecretEnc) > 0, RedirectURI: oidcauth.CanonicalRedirectURI(), Scopes: p.Scopes,
		Enabled: p.Enabled, IsDefault: p.IsDefault, SortOrder: p.SortOrder, EmailDomains: p.EmailDomains,
		EmailClaim: p.EmailClaim, NameClaim: p.NameClaim, GroupsClaim: p.GroupsClaim, JITEnabled: p.JitEnabled,
		DefaultRole: p.DefaultRole, AllowedEmailDomains: p.AllowedEmailDomains,
		RequireEmailVerified: p.RequireEmailVerified, GroupSyncMode: p.GroupSyncMode,
		GroupPrefix: p.GroupPrefix, Extra: extra,
	}
}

func boolDefault(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func writeToInput(body oidcProviderWrite) oidcauth.ProviderInput {
	return oidcauth.ProviderInput{
		Name: body.Name, DisplayName: body.DisplayName, Issuer: body.Issuer, ClientID: body.ClientID,
		RedirectURI: body.RedirectURI, Scopes: body.Scopes, Enabled: body.Enabled, IsDefault: body.IsDefault,
		SortOrder: body.SortOrder, EmailDomains: body.EmailDomains, EmailClaim: body.EmailClaim,
		NameClaim: body.NameClaim, GroupsClaim: body.GroupsClaim, JITEnabled: boolDefault(body.JITEnabled, true),
		DefaultRole: body.DefaultRole, AllowedEmailDomains: body.AllowedEmailDomains,
		RequireEmailVerified: boolDefault(body.RequireEmailVerified, true),
		GroupSyncMode:        body.GroupSyncMode, GroupPrefix: body.GroupPrefix,
	}
}

func extraBytes(v any) []byte {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

func oidcAdminValidateHRD(ctxProviders []db.GratiaOIDCProvider, in oidcauth.ProviderInput, selfName string) error {
	if !in.Enabled || len(in.EmailDomains) == 0 {
		return nil
	}
	others := make([]struct {
		Name    string
		Enabled bool
		Domains []string
	}, 0, len(ctxProviders))
	for _, p := range ctxProviders {
		others = append(others, struct {
			Name    string
			Enabled bool
			Domains []string
		}{Name: p.Name, Enabled: p.Enabled, Domains: p.EmailDomains})
	}
	if hit := oidcauth.HRDConflict(selfName, in.EmailDomains, others); hit != "" {
		return oidcauth.ErrDomainConflict
	}
	return nil
}

func oidcWriteError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, oidcauth.ErrJITDomains), errors.Is(err, oidcauth.ErrDefaultRole),
		errors.Is(err, oidcauth.ErrInvalidName), errors.Is(err, oidcauth.ErrInvalidIssuer),
		errors.Is(err, oidcauth.ErrInvalidDomain), errors.Is(err, oidcauth.ErrDomainConflict),
		errors.Is(err, oidcauth.ErrMapSuperadmin):
		httpx.WriteError(w, http.StatusUnprocessableEntity, oidcauth.ErrorCode(err))
		return true
	default:
		if strings.Contains(err.Error(), "invalid group_sync_mode") || strings.Contains(err.Error(), "client_id") {
			httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
			return true
		}
		return false
	}
}

// OIDCStatus is GET /api/v1/admin/oidc/status
func OIDCStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"sso_enabled":  oidcauth.SSOEnabled(),
		"redirect_uri": oidcauth.DefaultRedirectURI(),
		"kill_switch":  !oidcauth.SSOEnabled(),
		"env_var":      "GRATIA_OIDC_ENABLED",
	})
}

// ListAdminOIDCProviders is GET /api/v1/admin/oidc/providers
func ListAdminOIDCProviders(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := queries.ListOIDCProviders(r.Context())
		if err != nil {
			httpx.WriteInternalError(w, "handlers/oidc", err)
			return
		}
		out := make([]oidcProviderAPI, 0, len(rows))
		for _, p := range rows {
			out = append(out, oidcProviderToAPI(p))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}
}

// CreateAdminOIDCProvider is POST /api/v1/admin/oidc/providers
func CreateAdminOIDCProvider(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body oidcProviderWrite
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid body")
			return
		}
		in := writeToInput(body)
		if err := oidcauth.NormalizeAndValidate(&in); err != nil {
			if oidcWriteError(w, err) {
				return
			}
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		all, _ := queries.ListOIDCProviders(r.Context())
		if err := oidcAdminValidateHRD(all, in, in.Name); err != nil {
			oidcWriteError(w, err)
			return
		}
		var enc []byte
		if strings.TrimSpace(body.ClientSecret) != "" {
			b, err := webhooks.EncryptSecret(strings.TrimSpace(body.ClientSecret))
			if err != nil {
				httpx.WriteInternalError(w, "handlers/oidc", err)
				return
			}
			enc = b
		}
		if in.IsDefault {
			_ = queries.ClearOIDCProviderDefaults(r.Context(), uuid.Nil)
		}
		row, err := queries.CreateOIDCProvider(r.Context(), db.CreateOIDCProviderParams{
			Name: in.Name, DisplayName: in.DisplayName, Issuer: in.Issuer, ClientID: in.ClientID,
			ClientSecretEnc: enc, RedirectURI: in.RedirectURI, Scopes: in.Scopes, Enabled: in.Enabled,
			IsDefault: in.IsDefault, SortOrder: in.SortOrder, EmailDomains: in.EmailDomains,
			EmailClaim: in.EmailClaim, NameClaim: in.NameClaim, GroupsClaim: in.GroupsClaim,
			JitEnabled: in.JITEnabled, DefaultRole: in.DefaultRole, AllowedEmailDomains: in.AllowedEmailDomains,
			RequireEmailVerified: in.RequireEmailVerified, GroupSyncMode: in.GroupSyncMode,
			GroupPrefix: in.GroupPrefix, Extra: extraBytes(body.Extra),
		})
		if err != nil {
			httpx.WriteError(w, http.StatusConflict, "provider name or issuer already exists")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(oidcProviderToAPI(row))
	}
}

// GetAdminOIDCProvider is GET /api/v1/admin/oidc/providers/{id}
func GetAdminOIDCProvider(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid id")
			return
		}
		row, err := queries.GetOIDCProvider(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(oidcProviderToAPI(row))
	}
}

// UpdateAdminOIDCProvider is PUT /api/v1/admin/oidc/providers/{id}
func UpdateAdminOIDCProvider(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid id")
			return
		}
		cur, err := queries.GetOIDCProvider(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		var body oidcProviderWrite
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid body")
			return
		}
		in := writeToInput(body)
		if in.Name == "" {
			in.Name = cur.Name
		}
		if err := oidcauth.NormalizeAndValidate(&in); err != nil {
			if oidcWriteError(w, err) {
				return
			}
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		all, _ := queries.ListOIDCProviders(r.Context())
		if err := oidcAdminValidateHRD(all, in, in.Name); err != nil {
			oidcWriteError(w, err)
			return
		}
		if in.IsDefault {
			_ = queries.ClearOIDCProviderDefaults(r.Context(), id)
		}
		row, err := queries.UpdateOIDCProvider(r.Context(), db.UpdateOIDCProviderParams{
			Name: in.Name, DisplayName: in.DisplayName, Issuer: in.Issuer, ClientID: in.ClientID,
			RedirectURI: in.RedirectURI, Scopes: in.Scopes, Enabled: in.Enabled, IsDefault: in.IsDefault,
			SortOrder: in.SortOrder, EmailDomains: in.EmailDomains, EmailClaim: in.EmailClaim,
			NameClaim: in.NameClaim, GroupsClaim: in.GroupsClaim, JitEnabled: in.JITEnabled,
			DefaultRole: in.DefaultRole, AllowedEmailDomains: in.AllowedEmailDomains,
			RequireEmailVerified: in.RequireEmailVerified, GroupSyncMode: in.GroupSyncMode,
			GroupPrefix: in.GroupPrefix, Extra: extraBytes(body.Extra), ID: id,
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/oidc", err)
			return
		}
		if strings.TrimSpace(body.ClientSecret) != "" {
			enc, err := webhooks.EncryptSecret(strings.TrimSpace(body.ClientSecret))
			if err != nil {
				httpx.WriteInternalError(w, "handlers/oidc", err)
				return
			}
			_ = queries.UpdateOIDCProviderSecret(r.Context(), db.UpdateOIDCProviderSecretParams{
				ClientSecretEnc: enc, ID: id,
			})
			row.ClientSecretEnc = enc
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(oidcProviderToAPI(row))
	}
}

// DeleteAdminOIDCProvider is DELETE /api/v1/admin/oidc/providers/{id}
func DeleteAdminOIDCProvider(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid id")
			return
		}
		if err := queries.DeleteOIDCProvider(r.Context(), id); err != nil {
			httpx.WriteInternalError(w, "handlers/oidc", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type oidcMapWrite struct {
	IdpValue string `json:"idp_value"`
	MapKind  string `json:"map_kind"`
	Target   string `json:"target"`
}

// PutAdminOIDCMaps replaces maps for a provider (rbac.manage).
func PutAdminOIDCMaps(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid id")
			return
		}
		if _, err := queries.GetOIDCProvider(r.Context(), id); err != nil {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		var body struct {
			Maps []oidcMapWrite `json:"maps"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid body")
			return
		}
		resolved := make([]db.InsertOIDCGroupMapParams, 0, len(body.Maps))
		for _, m := range body.Maps {
			kind := strings.TrimSpace(m.MapKind)
			target := strings.TrimSpace(m.Target)
			val := strings.TrimSpace(m.IdpValue)
			if val == "" || target == "" {
				httpx.WriteError(w, http.StatusUnprocessableEntity, "idp_value and target required")
				return
			}
			if err := oidcauth.ValidateMapTarget(kind, target); err != nil {
				oidcWriteError(w, err)
				return
			}
			var targetID uuid.UUID
			switch kind {
			case "role":
				role, err := queries.GetRoleByName(r.Context(), target)
				if err != nil {
					httpx.WriteError(w, http.StatusUnprocessableEntity, "unknown role "+target)
					return
				}
				targetID = role.ID
			case "user_group":
				g, err := queries.GetUserGroupByName(r.Context(), target)
				if err != nil {
					httpx.WriteError(w, http.StatusUnprocessableEntity, "unknown group "+target)
					return
				}
				targetID = g.ID
			default:
				httpx.WriteError(w, http.StatusUnprocessableEntity, "map_kind must be role or user_group")
				return
			}
			resolved = append(resolved, db.InsertOIDCGroupMapParams{
				ProviderID: id, IdpValue: val, MapKind: kind, TargetID: targetID,
			})
		}
		if err := queries.ClearOIDCGroupMaps(r.Context(), id); err != nil {
			httpx.WriteInternalError(w, "handlers/oidc", err)
			return
		}
		for _, p := range resolved {
			if err := queries.InsertOIDCGroupMap(r.Context(), p); err != nil {
				httpx.WriteInternalError(w, "handlers/oidc", err)
				return
			}
		}
		ListAdminOIDCMaps(queries).ServeHTTP(w, r)
	}
}

// ListAdminOIDCMaps is GET /api/v1/admin/oidc/providers/{id}/maps
func ListAdminOIDCMaps(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid id")
			return
		}
		rows, err := queries.ListOIDCGroupMaps(r.Context(), id)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/oidc", err)
			return
		}
		out := make([]map[string]any, 0, len(rows))
		for _, m := range rows {
			item := map[string]any{"id": m.ID, "idp_value": m.IdpValue, "map_kind": m.MapKind, "target_id": m.TargetID}
			switch m.MapKind {
			case "role":
				if role, err := queries.GetRoleByID(r.Context(), m.TargetID); err == nil {
					item["target"] = role.Name
				}
			case "user_group":
				if g, err := queries.GetUserGroupByID(r.Context(), m.TargetID); err == nil {
					item["target"] = g.Name
				}
			}
			out = append(out, item)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"maps": out})
	}
}

// TestAdminOIDCProvider hits discovery (no login).
func TestAdminOIDCProvider(queries *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		issuer := ""
		if id != "" && id != "preview" {
			pid, err := uuid.Parse(id)
			if err == nil {
				row, err := queries.GetOIDCProvider(r.Context(), pid)
				if err == nil {
					issuer = row.Issuer
				}
			}
		}
		if issuer == "" {
			var body struct {
				Issuer string `json:"issuer"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			issuer = strings.TrimSpace(body.Issuer)
		}
		if issuer == "" {
			httpx.WriteError(w, http.StatusBadRequest, "issuer required")
			return
		}
		issuer = strings.TrimRight(issuer, "/")
		if err := oidcauth.ValidateIssuerURL(issuer); err != nil {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "invalid_issuer")
			return
		}
		info, err := oidcauth.TestDiscovery(r.Context(), issuer)
		if err != nil {
			log.Printf("oidc admin discovery failed")
			httpx.WriteError(w, http.StatusBadGateway, "discovery failed")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(info)
	}
}
