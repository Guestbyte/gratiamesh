package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/tools"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type MCPServerRequest struct {
	Name         string          `json:"name"`
	URL          string          `json:"url"`
	Enabled      *bool           `json:"enabled"`
	Config       json.RawMessage `json:"config,omitempty"`
	AllowedTools *[]string       `json:"allowed_tools,omitempty"` // admin gate; merged into config
}

type mcpServerPublic struct {
	ID           uuid.UUID       `json:"id"`
	Name         string          `json:"name"`
	URL          string          `json:"url"`
	Enabled      bool            `json:"enabled"`
	Config       json.RawMessage `json:"config"`
	AllowedTools *[]string       `json:"allowed_tools"`
	CreatedAt    interface{}     `json:"createdAt"`
	UpdatedAt    interface{}     `json:"updatedAt"`
}

func mcpServerToPublic(srv db.GratiaMCPServer) mcpServerPublic {
	cfg := json.RawMessage(`{}`)
	if len(srv.Config) > 0 {
		cfg = json.RawMessage(srv.Config)
	}
	g := tools.ParseMCPServerGate(srv.Config)
	return mcpServerPublic{
		ID:           srv.ID,
		Name:         srv.Name,
		URL:          srv.URL,
		Enabled:      srv.Enabled,
		Config:       cfg,
		AllowedTools: g.AllowedTools,
		CreatedAt:    srv.CreatedAt,
		UpdatedAt:    srv.UpdatedAt,
	}
}

func mergeMCPServerConfig(cfg json.RawMessage, allowed *[]string) json.RawMessage {
	base := map[string]interface{}{}
	if len(cfg) > 0 {
		_ = json.Unmarshal(cfg, &base)
	}
	if allowed != nil {
		if len(*allowed) == 0 {
			delete(base, "allowed_tools")
		} else {
			base["allowed_tools"] = *allowed
		}
	}
	out, err := json.Marshal(base)
	if err != nil || len(out) == 0 {
		return []byte("{}")
	}
	return out
}

func writeMCPServerJSON(w http.ResponseWriter, status int, srv db.GratiaMCPServer) {
	w.Header().Set("Content-Type", "application/json")
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	_ = json.NewEncoder(w).Encode(mcpServerToPublic(srv))
}

func ListMCPServers(w http.ResponseWriter, r *http.Request) {
	items, err := db.New(db.Pool).ListMCPServers(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/mcp", err)
		return
	}
	out := make([]mcpServerPublic, 0, len(items))
	for _, it := range items {
		out = append(out, mcpServerToPublic(it))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func CreateMCPServer(w http.ResponseWriter, r *http.Request) {
	var req MCPServerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" || req.URL == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name and url required")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	cfg := mergeMCPServerConfig(req.Config, req.AllowedTools)
	srv, err := db.New(db.Pool).CreateMCPServer(r.Context(), db.CreateMCPServerParams{
		Name: req.Name, URL: req.URL, Enabled: enabled, Config: cfg,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/mcp", err)
		return
	}
	writeMCPServerJSON(w, http.StatusCreated, srv)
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
	writeMCPServerJSON(w, http.StatusOK, srv)
}

func UpdateMCPServer(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	existing, err := db.New(db.Pool).GetMCPServerByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var req MCPServerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := req.Name
	if name == "" {
		name = existing.Name
	}
	url := req.URL
	if url == "" {
		url = existing.URL
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	baseCfg := json.RawMessage(existing.Config)
	if len(req.Config) > 0 {
		baseCfg = req.Config
	}
	cfg := mergeMCPServerConfig(baseCfg, req.AllowedTools)
	srv, err := db.New(db.Pool).UpdateMCPServer(r.Context(), db.UpdateMCPServerParams{
		ID: id, Name: name, URL: url, Enabled: enabled, Config: cfg,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/mcp", err)
		return
	}
	writeMCPServerJSON(w, http.StatusOK, srv)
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
