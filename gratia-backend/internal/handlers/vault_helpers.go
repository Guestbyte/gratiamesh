package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/rbac"
	"gratia/internal/vaultsvc"

	"github.com/google/uuid"
)

const (
	permSecretsRead            = "secrets.read"
	permSecretsReadAllMetadata = "secrets.read_all_metadata"
	permSecretsOwn             = "secrets.own"
	permSecretsBindShared      = "secrets.bind_shared"
	permSecretsManage          = "secrets.manage"
)

type vaultWriteReq struct {
	Name           string          `json:"name"`
	DisplayName    string          `json:"display_name"`
	CredentialType string          `json:"credential_type"`
	AuthConfig     json.RawMessage `json:"auth_config"`
	Value          string          `json:"value"`
}

type vaultBindReq struct {
	ConsumerKind string                     `json:"consumer_kind"`
	ConsumerID   string                     `json:"consumer_id"`
	Alias        string                     `json:"alias"`
	Purpose      string                     `json:"purpose"`
	Destination  vaultsvc.DestinationPolicy `json:"destination"`
}

type vaultGrantReq struct {
	GranteeKind string `json:"grantee_kind"`
	GranteeID   string `json:"grantee_id"`
	Level       string `json:"level"`
}

func vaultSvc() *vaultsvc.Service { return vaultsvc.New(db.Pool) }

func vaultActor(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	raw, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return uuid.Nil, false
	}
	return id, true
}

func vaultHas(ctx context.Context, q *db.Queries, uid uuid.UUID, code string) bool {
	ok, err := rbac.Shared(q).HasPermission(ctx, uid, code)
	return err == nil && ok
}

func writeVaultErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, vaultsvc.ErrNotFound), errors.Is(err, vaultsvc.ErrForbidden):
		httpx.WriteError(w, http.StatusNotFound, "not found")
	case errors.Is(err, vaultsvc.ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, vaultsvc.ErrKEKMissing):
		httpx.WriteError(w, http.StatusServiceUnavailable, "vault master key not configured")
	case errors.Is(err, vaultsvc.ErrBindingsExist):
		httpx.WriteError(w, http.StatusConflict, "secret still has bindings")
	case errors.Is(err, vaultsvc.ErrDisabled):
		httpx.WriteError(w, http.StatusConflict, "secret disabled")
	default:
		httpx.WriteInternalError(w, "handlers/vault", err)
	}
}

func vaultBindingPublic(b db.GratiaVaultSecretBinding) map[string]any {
	out := map[string]any{
		"id": b.ID, "secret_id": b.SecretID, "consumer_kind": b.ConsumerKind,
		"consumer_id": b.ConsumerID, "alias": b.Alias, "purpose": b.Purpose,
		"destination": json.RawMessage(b.Destination), "created_at": b.CreatedAt.Time,
	}
	if b.CreatedBy.Valid {
		out["created_by"] = b.CreatedBy.UUID
	}
	return out
}

func vaultGrantPublic(g db.GratiaVaultSecretGrant) map[string]any {
	out := map[string]any{
		"id": g.ID, "secret_id": g.SecretID, "grantee_kind": g.GranteeKind,
		"grantee_id": g.GranteeID, "level": g.GrantLevel, "created_at": g.CreatedAt.Time,
	}
	if g.CreatedBy.Valid {
		out["created_by"] = g.CreatedBy.UUID
	}
	return out
}

// canSeeSecret: manage / read_all_metadata → any; else owner or grant. Invisible → false (404).
func canSeeSecret(ctx context.Context, q *db.Queries, actor uuid.UUID, meta vaultsvc.SecretMeta) bool {
	if vaultHas(ctx, q, actor, permSecretsManage) || vaultHas(ctx, q, actor, permSecretsReadAllMetadata) {
		return true
	}
	if meta.CreatedBy != nil && *meta.CreatedBy == actor {
		return true
	}
	ok, err := q.HasVaultSecretGrant(ctx, db.HasVaultSecretGrantParams{SecretID: meta.ID, GranteeID: actor})
	return err == nil && ok
}

// canManageSecret: secrets.manage OR (secrets.own + owner).
func canManageSecret(ctx context.Context, q *db.Queries, actor uuid.UUID, meta vaultsvc.SecretMeta) bool {
	if vaultHas(ctx, q, actor, permSecretsManage) {
		return true
	}
	return vaultHas(ctx, q, actor, permSecretsOwn) && meta.CreatedBy != nil && *meta.CreatedBy == actor
}

func canBindSecret(ctx context.Context, q *db.Queries, actor uuid.UUID, meta vaultsvc.SecretMeta) bool {
	if canManageSecret(ctx, q, actor, meta) {
		return true
	}
	if !vaultHas(ctx, q, actor, permSecretsBindShared) {
		return false
	}
	ok, err := q.HasVaultSecretGrant(ctx, db.HasVaultSecretGrantParams{SecretID: meta.ID, GranteeID: actor})
	return err == nil && ok
}

func loadVisibleSecret(w http.ResponseWriter, r *http.Request, q *db.Queries, actor, id uuid.UUID) (vaultsvc.SecretMeta, bool) {
	meta, err := vaultSvc().Get(r.Context(), id)
	if err != nil {
		writeVaultErr(w, err)
		return vaultsvc.SecretMeta{}, false
	}
	if !canSeeSecret(r.Context(), q, actor, meta) {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return vaultsvc.SecretMeta{}, false
	}
	return meta, true
}
