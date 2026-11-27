package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/vaultsvc"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// ListVaultSecrets handles GET /api/v1/vault/secrets.
func ListVaultSecrets(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	actor, ok := vaultActor(w, r)
	if !ok {
		return
	}
	if !requireAnyPerm(w, r, q, permSecretsRead, permSecretsManage, permSecretsReadAllMetadata) {
		return
	}
	manageAll := vaultHas(r.Context(), q, actor, permSecretsManage) ||
		vaultHas(r.Context(), q, actor, permSecretsReadAllMetadata)
	items, err := vaultSvc().List(r.Context(), actor, manageAll)
	if err != nil {
		writeVaultErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// GetVaultSecret handles GET /api/v1/vault/secrets/{id}.
func GetVaultSecret(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	actor, ok := vaultActor(w, r)
	if !ok {
		return
	}
	if !requireAnyPerm(w, r, q, permSecretsRead, permSecretsManage, permSecretsReadAllMetadata) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	meta, ok := loadVisibleSecret(w, r, q, actor, id)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, meta)
}

// CreateVaultSecret handles POST /api/v1/vault/secrets.
func CreateVaultSecret(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	actor, ok := vaultActor(w, r)
	if !ok {
		return
	}
	if !requireAnyPerm(w, r, q, permSecretsOwn, permSecretsManage) {
		return
	}
	var req vaultWriteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	meta, err := vaultSvc().Create(r.Context(), vaultsvc.CreateInput{
		Name: strings.TrimSpace(req.Name), DisplayName: strings.TrimSpace(req.DisplayName),
		CredentialType: strings.TrimSpace(req.CredentialType), AuthConfig: req.AuthConfig,
		Value: []byte(req.Value), ActorID: actor,
	})
	if err != nil {
		writeVaultErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, meta)
}

// RotateVaultSecret handles POST /api/v1/vault/secrets/{id}/rotate.
func RotateVaultSecret(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	actor, ok := vaultActor(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	meta, ok := loadVisibleSecret(w, r, q, actor, id)
	if !ok {
		return
	}
	if !canManageSecret(r.Context(), q, actor, meta) {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var req vaultWriteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	out, err := vaultSvc().Rotate(r.Context(), vaultsvc.RotateInput{
		SecretID: id, Value: []byte(req.Value), ActorID: actor,
	})
	if err != nil {
		writeVaultErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func setVaultSecretStatus(w http.ResponseWriter, r *http.Request, status string) {
	q := db.New(db.Pool)
	actor, ok := vaultActor(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	meta, ok := loadVisibleSecret(w, r, q, actor, id)
	if !ok {
		return
	}
	if !canManageSecret(r.Context(), q, actor, meta) {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	out, err := vaultSvc().SetStatus(r.Context(), id, actor, status)
	if err != nil {
		writeVaultErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// DisableVaultSecret handles POST /api/v1/vault/secrets/{id}/disable.
func DisableVaultSecret(w http.ResponseWriter, r *http.Request) {
	setVaultSecretStatus(w, r, vaultsvc.StatusDisabled)
}

// EnableVaultSecret handles POST /api/v1/vault/secrets/{id}/enable.
func EnableVaultSecret(w http.ResponseWriter, r *http.Request) {
	setVaultSecretStatus(w, r, vaultsvc.StatusActive)
}

// DeleteVaultSecret handles DELETE /api/v1/vault/secrets/{id}.
func DeleteVaultSecret(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	actor, ok := vaultActor(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	meta, ok := loadVisibleSecret(w, r, q, actor, id)
	if !ok {
		return
	}
	if !canManageSecret(r.Context(), q, actor, meta) {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if err := vaultSvc().Delete(r.Context(), id, actor); err != nil {
		writeVaultErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
