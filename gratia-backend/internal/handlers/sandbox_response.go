package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// sandboxResponse serializes sandboxes with JSON fields as objects (not base64 []byte).
type sandboxResponse struct {
	ID                uuid.UUID          `json:"id"`
	Name              string             `json:"name"`
	RuntimeLanguage   string             `json:"runtimeLanguage"`
	Status            string             `json:"status"`
	MCPServerID       uuid.NullUUID      `json:"mcpServerId"`
	InternalBaseURL   pgtype.Text        `json:"internalBaseUrl"`
	Config            json.RawMessage    `json:"config"`
	PublishedSnapshot json.RawMessage    `json:"publishedSnapshot"`
	PublishedAt       pgtype.Timestamptz `json:"publishedAt"`
	CreatedAt         pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt         pgtype.Timestamptz `json:"updatedAt"`
	RuntimeKeyPrefix  string             `json:"runtimeKeyPrefix,omitempty"`
	RuntimeKeyRotated string             `json:"runtimeKeyRotatedAt,omitempty"`
	HasRuntimeKey     bool               `json:"hasRuntimeKey"`
}

type sandboxCommandResponse struct {
	ID                    uuid.UUID          `json:"id"`
	SandboxID             uuid.UUID          `json:"sandboxId"`
	Name                  string             `json:"name"`
	Description           pgtype.Text        `json:"description"`
	InputSchema           json.RawMessage    `json:"inputSchema"`
	OutputSchema          json.RawMessage    `json:"outputSchema"`
	SourceCode            string             `json:"sourceCode"`
	SourceLanguage        string             `json:"sourceLanguage"`
	Version               int32              `json:"version"`
	Enabled               bool               `json:"enabled"`
	ExecutionTimeoutSec   int32              `json:"executionTimeoutSec"`
	SourceVersions        json.RawMessage    `json:"sourceVersions"`
	CreatedAt             pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt             pgtype.Timestamptz `json:"updatedAt"`
}

func newSandboxResponse(s db.GratiaSandbox) sandboxResponse {
	r := sandboxResponse{
		ID:              s.ID,
		Name:            s.Name,
		RuntimeLanguage: s.RuntimeLanguage,
		Status:          s.Status,
		MCPServerID:     s.MCPServerID,
		InternalBaseURL: s.InternalBaseURL,
		PublishedAt:     s.PublishedAt,
		CreatedAt:       s.CreatedAt,
		UpdatedAt:       s.UpdatedAt,
		Config:          json.RawMessage("{}"),
	}
	if len(s.Config) > 0 {
		r.Config = json.RawMessage(s.Config)
	}
	if len(s.PublishedSnapshot) > 0 {
		r.PublishedSnapshot = json.RawMessage(s.PublishedSnapshot)
	}
	if s.RuntimeKeyPrefix.Valid {
		r.RuntimeKeyPrefix = s.RuntimeKeyPrefix.String
	}
	r.HasRuntimeKey = s.RuntimeKeyHash.Valid && s.RuntimeKeyHash.String != ""
	if s.RuntimeKeyRotatedAt.Valid {
		r.RuntimeKeyRotated = s.RuntimeKeyRotatedAt.Time.UTC().Format("2006-01-02T15:04:05Z")
	}
	return r
}

func newSandboxCommandResponse(c db.GratiaSandboxCommand) sandboxCommandResponse {
	r := sandboxCommandResponse{
		ID:                  c.ID,
		SandboxID:           c.SandboxID,
		Name:                c.Name,
		Description:         c.Description,
		SourceCode:          c.SourceCode,
		SourceLanguage:      c.SourceLanguage,
		Version:             c.Version,
		Enabled:             c.Enabled,
		ExecutionTimeoutSec: c.ExecutionTimeoutSec,
		CreatedAt:           c.CreatedAt,
		UpdatedAt:           c.UpdatedAt,
		InputSchema:         json.RawMessage("{}"),
		SourceVersions:      json.RawMessage("[]"),
	}
	if len(c.InputSchema) > 0 {
		r.InputSchema = json.RawMessage(c.InputSchema)
	}
	if len(c.OutputSchema) > 0 {
		r.OutputSchema = json.RawMessage(c.OutputSchema)
	}
	if len(c.SourceVersions) > 0 {
		r.SourceVersions = json.RawMessage(c.SourceVersions)
	}
	return r
}

func writeSandboxJSON(w http.ResponseWriter, status int, s db.GratiaSandbox) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newSandboxResponse(s))
}

func writeSandboxesJSON(w http.ResponseWriter, items []db.GratiaSandbox) {
	out := make([]sandboxResponse, len(items))
	for i, s := range items {
		out[i] = newSandboxResponse(s)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func writeSandboxCommandJSON(w http.ResponseWriter, status int, c db.GratiaSandboxCommand) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newSandboxCommandResponse(c))
}

func writeSandboxCommandSaveJSON(w http.ResponseWriter, status int, c db.GratiaSandboxCommand, syncedTools int, syncErr string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	payload := map[string]interface{}{
		"command":     newSandboxCommandResponse(c),
		"syncedTools": syncedTools,
	}
	if syncErr != "" {
		payload["syncError"] = syncErr
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func writeSandboxCommandsJSON(w http.ResponseWriter, items []db.GratiaSandboxCommand) {
	out := make([]sandboxCommandResponse, len(items))
	for i, c := range items {
		out[i] = newSandboxCommandResponse(c)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
