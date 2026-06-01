package handlers

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// ListProviderKeys lista todas las keys de un provider.
// GET /v1/providers/{provider}/keys
func ListProviderKeys(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	resp, err := bifrostAPI(http.MethodGet, "/api/providers/"+provider+"/keys", nil)
	writeProxy(w, resp, err)
}

// CreateProviderKey crea una nueva key para un provider.
// POST /v1/providers/{provider}/keys
func CreateProviderKey(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	body, _ := io.ReadAll(r.Body)
	resp, err := bifrostAPI(http.MethodPost, "/api/providers/"+provider+"/keys", body)
	writeProxy(w, resp, err)
}

// GetProviderKey obtiene una key específica.
// GET /v1/providers/{provider}/keys/{key_id}
func GetProviderKey(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	keyID := chi.URLParam(r, "key_id")
	resp, err := bifrostAPI(http.MethodGet, "/api/providers/"+provider+"/keys/"+keyID, nil)
	writeProxy(w, resp, err)
}

// UpdateProviderKey actualiza una key existente.
// PUT /v1/providers/{provider}/keys/{key_id}
func UpdateProviderKey(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	keyID := chi.URLParam(r, "key_id")
	body, _ := io.ReadAll(r.Body)
	resp, err := bifrostAPI(http.MethodPut, "/api/providers/"+provider+"/keys/"+keyID, body)
	writeProxy(w, resp, err)
}

// DeleteProviderKey elimina una key.
// DELETE /v1/providers/{provider}/keys/{key_id}
func DeleteProviderKey(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	keyID := chi.URLParam(r, "key_id")
	resp, err := bifrostAPI(http.MethodDelete, "/api/providers/"+provider+"/keys/"+keyID, nil)
	writeProxy(w, resp, err)
}

// ListAllProviderKeys retrieves all keys across providers.
func ListAllProviderKeys(w http.ResponseWriter, r *http.Request) {
	resp, err := bifrostAPI(http.MethodGet, "/api/keys", nil)
	writeProxy(w, resp, err)
}
