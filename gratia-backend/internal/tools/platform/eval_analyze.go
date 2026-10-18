package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/rbac"

	"github.com/jackc/pgx/v5"
)

func init() {
	register("eval.datasets.analyze", actionAnalyzeEvalDataset)
}

func actionAnalyzeEvalDataset(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		VersionID string `json:"version_id"`
		Limit     int    `json:"limit"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	datasetID := strings.TrimSpace(params.ID)
	if datasetID == "" && strings.TrimSpace(params.Name) != "" {
		ds, err := resolveEvalDataset(ctx, queries, "", params.Name)
		if err != nil {
			return "", err
		}
		datasetID = ds.ID.String()
	}
	versionID, err := resolveEvalDatasetVersionID(ctx, queries, datasetID, params.VersionID)
	if err != nil {
		return "", err
	}
	limit := 50
	if params.Limit > 0 && params.Limit < limit {
		limit = params.Limit
	}
	rows, err := queries.ListEvalDatasetRows(ctx, db.ListEvalDatasetRowsParams{
		DatasetVersionID: versionID,
		Limit:            int32(limit),
		Offset:           0,
	})
	if err != nil {
		return "", fmt.Errorf("list dataset rows: %w", err)
	}
	ver, err := queries.GetEvalDatasetVersionByID(ctx, versionID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("dataset version not found")
		}
		return "", err
	}
	queriesList := make([]string, 0, len(rows))
	for _, row := range rows {
		q := extractRowQuery(row.Input)
		if q != "" {
			queriesList = append(queriesList, q)
		}
	}
	report := eval.AnalyzeDatasetGaps(queriesList)
	out := map[string]any{
		"dataset_version_id": versionID.String(),
		"version":            ver.Version,
		"row_count":          ver.RowCount,
		"rows_scanned":       len(rows),
		"coverage_notes":     report.CoverageNotes,
		"missing_categories": report.MissingCategories,
		"suggested_cases":    report.SuggestedCases,
	}
	return encodeJSON(out)
}

func extractRowQuery(input []byte) string {
	if len(input) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(input, &m); err != nil {
		return ""
	}
	if q, ok := m["query"].(string); ok {
		return strings.TrimSpace(q)
	}
	return ""
}
