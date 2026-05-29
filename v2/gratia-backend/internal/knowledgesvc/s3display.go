package knowledgesvc

import (
	"context"
	"encoding/json"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
)

// S3DisplayLocation is bucket + folder for UI (no credentials).
type S3DisplayLocation struct {
	Mode   string `json:"mode"`
	Bucket string `json:"bucket"`
	Prefix string `json:"prefix"`
}

// S3DisplayLocationFor returns resolved bucket and path prefix for list/detail UI.
func S3DisplayLocationFor(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, datasourceConfigs map[uuid.UUID]storage.InlineS3Config) S3DisplayLocation {
	if k.SourceType != "s3" {
		return S3DisplayLocation{}
	}
	mode := strings.TrimSpace(pgText(k.S3ConnectionMode))
	if mode == "" {
		mode = "platform"
	}
	prefix := strings.Trim(pgText(k.S3Prefix), "/")
	bucket := strings.TrimSpace(pgText(k.S3Bucket))

	switch mode {
	case "platform":
		if bucket == "" {
			bucket = storage.ConfigFromEnv().Bucket
		}
	case "external_inline":
		var cfg storage.InlineS3Config
		if len(k.S3InlineConfig) > 0 && json.Unmarshal(k.S3InlineConfig, &cfg) == nil {
			if bucket == "" {
				bucket = strings.TrimSpace(cfg.BucketName)
			}
			if prefix == "" {
				prefix = strings.Trim(cfg.PathPrefix, "/")
			}
		}
	case "external_datasource":
		if k.DatasourceID.Valid && datasourceConfigs != nil {
			if cfg, ok := datasourceConfigs[k.DatasourceID.UUID]; ok {
				if bucket == "" {
					bucket = strings.TrimSpace(cfg.BucketName)
				}
				if prefix == "" {
					prefix = strings.Trim(cfg.PathPrefix, "/")
				}
			}
		} else if k.DatasourceID.Valid && q != nil {
			ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID)
			if err == nil {
				var cfg storage.InlineS3Config
				if json.Unmarshal(ds.Config, &cfg) == nil {
					if bucket == "" {
						bucket = strings.TrimSpace(cfg.BucketName)
					}
					if prefix == "" {
						prefix = strings.Trim(cfg.PathPrefix, "/")
					}
				}
			}
		}
	}

	return S3DisplayLocation{Mode: mode, Bucket: bucket, Prefix: prefix}
}
