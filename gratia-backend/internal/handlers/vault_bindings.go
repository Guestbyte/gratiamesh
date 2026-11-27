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

// ListVaultSecretBindings handles GET /api/v1/vault/secrets/{id}/bindings.
func ListVaultSecretBindings(w http.ResponseWriter, r *http.Request) {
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
	if _, ok := loadVisibleSecret(w, r, q, actor, id); !ok {
		return
	}
	rows, err := q.ListVaultSecretBindingsBySecret(r.Context(), id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/vault", err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, b := range rows {
		out = append(out, vaultBindingPublic(b))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

// CreateVaultSecretBinding handles POST /api/v1/vault/secrets/{id}/bindings.
func CreateVaultSecretBinding(w http.ResponseWriter, r *http.Request) {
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
	if !canBindSecret(r.Context(), q, actor, meta) {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var req vaultBindReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	consumerID, err := uuid.Parse(strings.TrimSpace(req.ConsumerID))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid consumer_id")
		return
	}
	row, err := vaultSvc().Bind(r.Context(), vaultsvc.BindInput{
		SecretID: id, ConsumerKind: strings.TrimSpace(req.ConsumerKind), ConsumerID: consumerID,
		Alias: strings.TrimSpace(req.Alias), Purpose: strings.TrimSpace(req.Purpose),
		Destination: req.Destination, ActorID: actor,
	})
	if err != nil {
		writeVaultErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, vaultBindingPublic(row))
}

// DeleteVaultSecretBinding handles DELETE /api/v1/vault/bindings/{id}.
func DeleteVaultSecretBinding(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	actor, ok := vaultActor(w, r)
	if !ok {
		return
	}
	if !requireAnyPerm(w, r, q, permSecretsOwn, permSecretsManage) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := vaultSvc().Unbind(r.Context(), id, actor); err != nil {
		writeVaultErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListVaultSecretGrants handles GET /api/v1/vault/secrets/{id}/grants.
func ListVaultSecretGrants(w http.ResponseWriter, r *http.Request) {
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
	rows, err := q.ListVaultSecretGrants(r.Context(), id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/vault", err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, g := range rows {
		out = append(out, vaultGrantPublic(g))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

// CreateVaultSecretGrant handles POST /api/v1/vault/secrets/{id}/grants.
func CreateVaultSecretGrant(w http.ResponseWriter, r *http.Request) {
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
	var req vaultGrantReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	granteeID, err := uuid.Parse(strings.TrimSpace(req.GranteeID))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid grantee_id")
		return
	}
	row, err := vaultSvc().Grant(r.Context(), vaultsvc.GrantInput{
		SecretID: id, GranteeKind: strings.TrimSpace(req.GranteeKind),
		GranteeID: granteeID, Level: strings.TrimSpace(req.Level), ActorID: actor,
	})
	if err != nil {
		writeVaultErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, vaultGrantPublic(row))
}
