package db

import "context"

const getAllowedLLMRegions = `-- name: GetAllowedLLMRegions :one
SELECT allowed_llm_regions FROM gratia.app_settings LIMIT 1
`

func (q *Queries) GetAllowedLLMRegions(ctx context.Context) ([]string, error) {
	var regions []string
	err := q.db.QueryRow(ctx, getAllowedLLMRegions).Scan(&regions)
	return regions, err
}

const updateAllowedLLMRegions = `-- name: UpdateAllowedLLMRegions :one
UPDATE gratia.app_settings
SET allowed_llm_regions = $1, updated_at = now()
RETURNING allowed_llm_regions
`

func (q *Queries) UpdateAllowedLLMRegions(ctx context.Context, regions []string) ([]string, error) {
	if regions == nil {
		regions = []string{}
	}
	var out []string
	err := q.db.QueryRow(ctx, updateAllowedLLMRegions, regions).Scan(&out)
	return out, err
}
