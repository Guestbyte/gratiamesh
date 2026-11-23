package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/datasources"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// datasourceResponse serializes datasources with config as a JSON object
// (not base64 []byte) and with secrets redacted for API clients.
type datasourceResponse struct {
	ID               uuid.UUID          `json:"id"`
	Name             string             `json:"name"`
	Slug             string             `json:"slug"`
	Kind             string             `json:"kind"`
	Config           json.RawMessage    `json:"config"`
	Status           string             `json:"status"`
	LastProbedAt     pgtype.Timestamptz `json:"lastProbedAt"`
	LastProbeError   pgtype.Text        `json:"lastProbeError"`
	CreatedAt        pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt        pgtype.Timestamptz `json:"updatedAt"`
	SecretsEncrypted bool               `json:"secrets_encrypted"`
}

func newDatasourceResponse(ds db.GratiaDatasource) datasourceResponse {
	cfg := datasources.RedactConfigJSON(ds.Config)
	if len(cfg) == 0 {
		cfg = json.RawMessage(`{}`)
	}
	return datasourceResponse{
		ID:               ds.ID,
		Name:             ds.Name,
		Slug:             ds.Slug,
		Kind:             ds.Kind,
		Config:           json.RawMessage(cfg),
		Status:           ds.Status,
		LastProbedAt:     ds.LastProbedAt,
		LastProbeError:   ds.LastProbeError,
		CreatedAt:        ds.CreatedAt,
		UpdatedAt:        ds.UpdatedAt,
		SecretsEncrypted: len(ds.ConfigSecretEnc) > 0,
	}
}

func writeDatasourceJSON(w http.ResponseWriter, status int, ds db.GratiaDatasource) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newDatasourceResponse(ds))
}

func writeDatasourcesJSON(w http.ResponseWriter, rows []db.GratiaDatasource) {
	out := make([]datasourceResponse, len(rows))
	for i := range rows {
		out[i] = newDatasourceResponse(rows[i])
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
