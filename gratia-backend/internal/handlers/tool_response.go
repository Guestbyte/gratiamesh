package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// toolResponse serializes tools with config as a JSON object (not base64 []byte).
type toolResponse struct {
	ID          uuid.UUID          `json:"id"`
	Name        string             `json:"name"`
	ToolType    string             `json:"toolType"`
	Description pgtype.Text        `json:"description"`
	Config      json.RawMessage    `json:"config"`
	Enabled     bool               `json:"enabled"`
	CreatedAt   pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
}

func newToolResponse(t db.GratiaTool) toolResponse {
	r := toolResponse{
		ID:          t.ID,
		Name:        t.Name,
		ToolType:    t.ToolType,
		Description: t.Description,
		Enabled:     t.Enabled,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
		Config:      json.RawMessage("{}"),
	}
	if len(t.Config) > 0 {
		r.Config = json.RawMessage(t.Config)
	}
	return r
}

func writeToolJSON(w http.ResponseWriter, status int, tool db.GratiaTool) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newToolResponse(tool))
}

func writeToolsJSON(w http.ResponseWriter, tools []db.GratiaTool) {
	out := make([]toolResponse, len(tools))
	for i, t := range tools {
		out[i] = newToolResponse(t)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
