package handlers

import (
	"encoding/json"

	"gratia/internal/db"
	"gratia/internal/eval"
)

type createEvalDatasetRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type updateEvalDatasetRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type publishEvalVersionJSONRequest struct {
	Stage string      `json:"stage"`
	Tag   string      `json:"tag"`
	Rows  []eval.Case `json:"rows"`
}

type evalDatasetResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CreatedBy   string `json:"created_by"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

type evalVersionResponse struct {
	ID          string  `json:"id"`
	DatasetID   string  `json:"dataset_id"`
	Version     int32   `json:"version"`
	Stage       string  `json:"stage"`
	Tag         *string `json:"tag,omitempty"`
	RowCount    int32   `json:"row_count"`
	Checksum    string  `json:"checksum"`
	PublishedAt string  `json:"published_at"`
	PublishedBy string  `json:"published_by"`
	Recommended bool    `json:"exceeds_recommended,omitempty"`
}

type evalRowResponse struct {
	ID       string          `json:"id"`
	Position int32           `json:"position"`
	Input    json.RawMessage `json:"input"`
	Expected json.RawMessage `json:"expected"`
	Metadata json.RawMessage `json:"metadata"`
}

func evalDatasetToResponse(row db.GratiaEvalDataset) evalDatasetResponse {
	return evalDatasetResponse{
		ID:          row.ID.String(),
		Name:        row.Name,
		Description: row.Description,
		CreatedBy:   row.CreatedBy.String(),
		CreatedAt:   row.CreatedAt.Time.UTC().Format(timeRFC3339),
		UpdatedAt:   row.UpdatedAt.Time.UTC().Format(timeRFC3339),
	}
}

func evalVersionToResponse(row db.GratiaEvalDatasetVersion) evalVersionResponse {
	out := evalVersionResponse{
		ID:          row.ID.String(),
		DatasetID:   row.DatasetID.String(),
		Version:     row.Version,
		Stage:       row.Stage,
		RowCount:    row.RowCount,
		Checksum:    row.Checksum,
		PublishedAt: row.PublishedAt.Time.UTC().Format(timeRFC3339),
		PublishedBy: row.PublishedBy.String(),
		Recommended: eval.ExceedsRecommended(int(row.RowCount)),
	}
	if row.Tag.Valid {
		t := row.Tag.String
		out.Tag = &t
	}
	return out
}
