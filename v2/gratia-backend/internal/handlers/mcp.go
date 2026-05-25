package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type MCPServerRequest struct {
	Name    string          `json:"name"`
	URL     string          `json:"url"`
	Enabled bool            `json:"enabled"`
	Config  json.RawMessage `json:"config,omitempty"`
}

func ListMCPServers(w http.ResponseWriter, r *http.Request) {
	items, err := db.New(db.Pool).ListMCPServers(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/mcp", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

func CreateMCPServer(w http.ResponseWriter, r *http.Request) {
	var req MCPServerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" || req.URL == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name and url required")
		return
	}
	cfg := req.Config
	if len(cfg) == 0 {
		cfg = []byte("{}")
	}
	srv, err := db.New(db.Pool).CreateMCPServer(r.Context(), db.CreateMCPServerParams{
		Name: req.Name, URL: req.URL, Enabled: req.Enabled, Config: cfg,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/mcp", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(srv)
}

func GetMCPServer(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	srv, err := db.New(db.Pool).GetMCPServerByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(srv)
}

func UpdateMCPServer(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req MCPServerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	cfg := req.Config
	if len(cfg) == 0 {
		cfg = []byte("{}")
	}
	srv, err := db.New(db.Pool).UpdateMCPServer(r.Context(), db.UpdateMCPServerParams{
		ID: id, Name: req.Name, URL: req.URL, Enabled: req.Enabled, Config: cfg,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/mcp", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(srv)
}

func DeleteMCPServer(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := db.New(db.Pool).DeleteMCPServer(r.Context(), id); err != nil {
		httpx.WriteInternalError(w, "handlers/mcp", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
