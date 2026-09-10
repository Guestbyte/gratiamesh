package configbundle

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"
)

// MirrorSpec is the optional external S3/MinIO destination (D11).
type MirrorSpec struct {
	DatasourceName string `json:"datasource_name,omitempty"`
	Prefix         string `json:"prefix,omitempty"`
}

// MirrorMeta is persisted on config_exports.mirror_meta.
type MirrorMeta struct {
	Requested MirrorSpec `json:"requested,omitempty"`
	Status    string     `json:"status,omitempty"` // pending|ok|failed|skipped
	Key       string     `json:"key,omitempty"`
	Error     string     `json:"error,omitempty"`
}

// ParseMirrorMeta unmarshals mirror_meta JSON (empty → zero value).
func ParseMirrorMeta(raw []byte) MirrorMeta {
	var m MirrorMeta
	if len(raw) == 0 {
		return m
	}
	_ = json.Unmarshal(raw, &m)
	return m
}

// MarshalMirrorMeta encodes mirror metadata.
func MarshalMirrorMeta(m MirrorMeta) []byte {
	b, err := json.Marshal(m)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// ScheduleEncryptionPassphrase returns the server-side key for scheduled mode-C exports (§4.1).
func ScheduleEncryptionPassphrase() string {
	return strings.TrimSpace(os.Getenv("GRATIA_EXPORT_PASSPHRASE"))
}

// MirrorExportArtifact copies platform object bytes to a datasource S3/MinIO bucket.
func MirrorExportArtifact(ctx context.Context, q *db.Queries, dsName, prefix, objectName string, body []byte, contentType string) (objectKey string, err error) {
	dsName = strings.TrimSpace(dsName)
	if dsName == "" {
		return "", fmt.Errorf("configbundle: mirror datasource_name required")
	}
	ds, err := q.GetDatasourceBySlug(ctx, dsName)
	if err != nil {
		// fallback by name (first match)
		rows, lerr := q.ListDatasources(ctx)
		if lerr != nil {
			return "", fmt.Errorf("configbundle: list datasources: %w", lerr)
		}
		found := false
		for _, r := range rows {
			if r.Name == dsName || r.Slug == dsName {
				ds = r
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("configbundle: mirror datasource %q not found: %w", dsName, err)
		}
	}
	if ds.Kind != "s3" && ds.Kind != "minio" {
		return "", fmt.Errorf("configbundle: mirror datasource kind must be s3 or minio (got %s)", ds.Kind)
	}
	var cfg storage.InlineS3Config
	if err := json.Unmarshal(ds.Config, &cfg); err != nil {
		return "", fmt.Errorf("configbundle: mirror config: %w", err)
	}
	st, err := storage.StoreFromInlineConfig(cfg)
	if err != nil {
		return "", fmt.Errorf("configbundle: mirror store: %w", err)
	}
	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	if prefix == "" {
		prefix = "gratiamesh/exports"
	}
	objectName = strings.TrimLeft(strings.TrimSpace(objectName), "/")
	if objectName == "" {
		objectName = "bundle.tar.gz"
	}
	key := path.Join(prefix, objectName)
	if ct := strings.TrimSpace(contentType); ct == "" {
		contentType = "application/octet-stream"
	}
	if err := st.Put(ctx, key, contentType, body); err != nil {
		return "", fmt.Errorf("configbundle: mirror put: %w", err)
	}
	return key, nil
}
