package knowledgesvc

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// S3Connection holds a resolved store and bucket for a knowledge collection.
type S3Connection struct {
	Store  storage.Store
	Bucket string
	Prefix string
}

// DefaultPrefixFromKnowledgeName builds a stable folder under knowledge/ from the collection name.
func DefaultPrefixFromKnowledgeName(name string) string {
	var b strings.Builder
	b.WriteString("knowledge/")
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			if b.Len() > 0 && b.String()[b.Len()-1] != '-' {
				b.WriteByte('-')
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "knowledge" || s == "knowledge/" {
		return "knowledge/collection/"
	}
	return s + "/"
}

// ResolvePlatformCreatePrefix applies platform rules: explicit prefix, whole custom bucket, or name-based default.
func ResolvePlatformCreatePrefix(prefix, bucket, name string) (string, error) {
	prefix = NormalizePrefix(prefix)
	if prefix != "" {
		return prefix, nil
	}
	if strings.TrimSpace(bucket) != "" {
		return "", nil
	}
	if strings.TrimSpace(name) != "" {
		return NormalizePrefix(DefaultPrefixFromKnowledgeName(name)), nil
	}
	return "", fmt.Errorf("s3_prefix required for s3 knowledge")
}

// NormalizePrefix trims and ensures trailing slash for S3 listing.
func NormalizePrefix(p string) string {
	p = strings.Trim(strings.TrimSpace(p), "/")
	if p == "" {
		return ""
	}
	return p + "/"
}

// ResolveS3Connection returns the object store and bucket for a knowledge row.
func ResolveS3Connection(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (*S3Connection, error) {
	if k.SourceType != "s3" {
		return nil, fmt.Errorf("knowledge source is not s3")
	}
	mode := strings.TrimSpace(pgText(k.S3ConnectionMode))
	if mode == "" {
		mode = "platform"
	}
	prefix := NormalizePrefix(pgText(k.S3Prefix))

	switch mode {
	case "platform":
		st := storage.Default()
		if !st.Enabled() {
			return nil, fmt.Errorf("platform object storage not configured")
		}
		bucket := strings.TrimSpace(pgText(k.S3Bucket))
		if bucket == "" {
			bucket = storage.ConfigFromEnv().Bucket
		}
		return &S3Connection{Store: st, Bucket: bucket, Prefix: prefix}, nil
	case "external_inline":
		opened, err := openInline(k.S3InlineConfig, k.S3InlineSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("s3_inline_config: %w", err)
		}
		var cfg storage.InlineS3Config
		if len(opened) == 0 {
			return nil, fmt.Errorf("missing s3_inline_config")
		}
		if err := json.Unmarshal(opened, &cfg); err != nil {
			return nil, fmt.Errorf("invalid s3_inline_config: %w", err)
		}
		if prefix == "" {
			prefix = NormalizePrefix(cfg.PathPrefix)
		}
		st, err := storage.StoreFromInlineConfig(cfg)
		if err != nil {
			return nil, err
		}
		return &S3Connection{Store: st, Bucket: strings.TrimSpace(cfg.BucketName), Prefix: prefix}, nil
	case "external_datasource":
		if !k.DatasourceID.Valid {
			return nil, fmt.Errorf("datasource_id required")
		}
		ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID)
		if err != nil {
			return nil, fmt.Errorf("datasource: %w", err)
		}
		kind := strings.ToLower(strings.TrimSpace(ds.Kind))
		if kind != "s3" && kind != "minio" {
			return nil, fmt.Errorf("datasource kind must be s3")
		}
		raw, err := openInline(ds.Config, ds.ConfigSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("datasource config: %w", err)
		}
		var cfg storage.InlineS3Config
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("invalid datasource config: %w", err)
		}
		if prefix == "" {
			prefix = NormalizePrefix(cfg.PathPrefix)
		}
		st, err := storage.StoreFromInlineConfig(cfg)
		if err != nil {
			return nil, err
		}
		return &S3Connection{Store: st, Bucket: strings.TrimSpace(cfg.BucketName), Prefix: prefix}, nil
	default:
		return nil, fmt.Errorf("unsupported s3_connection_mode: %s", mode)
	}
}

// ResolveS3ConnectionFromProbeInput resolves store for probe API (no DB row).
func ResolveS3ConnectionFromProbeInput(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	platformBucket, prefix string,
) (*S3Connection, error) {
	mode = strings.TrimSpace(mode)
	prefix = NormalizePrefix(prefix)
	switch mode {
	case "platform":
		st := storage.Default()
		if !st.Enabled() {
			return nil, fmt.Errorf("platform object storage not configured")
		}
		bucket := strings.TrimSpace(platformBucket)
		if bucket == "" {
			bucket = storage.ConfigFromEnv().Bucket
		}
		return &S3Connection{Store: st, Bucket: bucket, Prefix: prefix}, nil
	case "external_inline":
		var cfg storage.InlineS3Config
		if err := json.Unmarshal(inlineJSON, &cfg); err != nil {
			return nil, fmt.Errorf("invalid s3_inline_config: %w", err)
		}
		if prefix == "" {
			prefix = NormalizePrefix(cfg.PathPrefix)
		}
		st, err := storage.StoreFromInlineConfig(cfg)
		if err != nil {
			return nil, err
		}
		return &S3Connection{Store: st, Bucket: strings.TrimSpace(cfg.BucketName), Prefix: prefix}, nil
	case "external_datasource":
		if datasourceID == uuid.Nil {
			return nil, fmt.Errorf("datasource_id required")
		}
		ds, err := q.GetDatasourceByID(ctx, datasourceID)
		if err != nil {
			return nil, err
		}
		raw, err := openedDatasourceConfig(ds.Config, ds.ConfigSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("datasource config: %w", err)
		}
		var cfg storage.InlineS3Config
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, err
		}
		if prefix == "" {
			prefix = NormalizePrefix(cfg.PathPrefix)
		}
		st, err := storage.StoreFromInlineConfig(cfg)
		if err != nil {
			return nil, err
		}
		return &S3Connection{Store: st, Bucket: strings.TrimSpace(cfg.BucketName), Prefix: prefix}, nil
	default:
		return nil, fmt.Errorf("unsupported s3_connection_mode")
	}
}

// MergeInlineS3Config overlays patch onto existing inline credentials (empty secret keeps prior).
func MergeInlineS3Config(existing []byte, patch json.RawMessage) ([]byte, error) {
	var base, delta storage.InlineS3Config
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &base); err != nil {
			return nil, err
		}
	}
	if len(patch) > 0 {
		if err := json.Unmarshal(patch, &delta); err != nil {
			return nil, err
		}
	}
	if v := strings.TrimSpace(delta.AWSAccessKeyID); v != "" {
		base.AWSAccessKeyID = v
	}
	if v := strings.TrimSpace(delta.AWSSecretAccessKey); v != "" {
		base.AWSSecretAccessKey = v
	}
	if v := strings.TrimSpace(delta.AWSRegion); v != "" {
		base.AWSRegion = v
	}
	if v := strings.TrimSpace(delta.BucketName); v != "" {
		base.BucketName = v
	}
	if delta.EndpointURL != "" {
		base.EndpointURL = strings.TrimRight(strings.TrimSpace(delta.EndpointURL), "/")
	}
	if v := strings.TrimSpace(delta.PathPrefix); v != "" {
		base.PathPrefix = v
	}
	if delta.ForcePathStyle != nil {
		base.ForcePathStyle = delta.ForcePathStyle
	}
	return json.Marshal(base)
}

func ValidateS3CreateInput(
	mode, prefix, datasourceID string,
	inlineJSON []byte,
) (pgtype.Text, uuid.NullUUID, []byte, error) {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		mode = "platform"
	}
	prefix = NormalizePrefix(prefix)
	switch mode {
	case "platform":
		// Prefix may be empty when syncing a dedicated custom bucket; resolved in create handler.
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{}, nil, nil
	case "external_datasource":
		id, err := uuid.Parse(strings.TrimSpace(datasourceID))
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid datasource_id")
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{UUID: id, Valid: true}, nil, nil
	case "external_inline":
		if len(inlineJSON) == 0 {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("s3_inline_config required")
		}
		var cfg storage.InlineS3Config
		if err := json.Unmarshal(inlineJSON, &cfg); err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid s3_inline_config")
		}
		if strings.TrimSpace(cfg.BucketName) == "" {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("bucket_name required")
		}
		if strings.TrimSpace(cfg.AWSAccessKeyID) == "" || strings.TrimSpace(cfg.AWSSecretAccessKey) == "" {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("aws credentials required")
		}
		if prefix == "" {
			prefix = NormalizePrefix(cfg.PathPrefix)
		}
		// Empty prefix syncs the whole bucket (same as probe + external_datasource).
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{}, inlineJSON, nil
	default:
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid s3_connection_mode")
	}
}
