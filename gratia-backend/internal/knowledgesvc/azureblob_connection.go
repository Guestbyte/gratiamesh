package knowledgesvc

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// AzureBlobConnection holds a resolved client and listing scope.
type AzureBlobConnection struct {
	Client      *azblob.Client
	Container   string
	Prefix      string
	FilePattern string
	InlineScope uuid.UUID
	Datasource  uuid.UUID
}

// ResolveAzureBlobConnection returns the blob client for a knowledge row.
func ResolveAzureBlobConnection(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (*AzureBlobConnection, error) {
	if k.SourceType != "azure_blob" {
		return nil, fmt.Errorf("knowledge source is not azure_blob")
	}
	mode := strings.TrimSpace(pgText(k.AzureBlobConnectionMode))
	prefix := NormalizePrefix(pgText(k.AzureBlobPrefix))
	pattern := strings.TrimSpace(k.AzureBlobFilePattern)
	if pattern == "" {
		pattern = "*"
	}
	cfg, err := loadAzureBlobConfig(ctx, q, k, mode)
	if err != nil {
		return nil, err
	}
	if prefix == "" {
		prefix = NormalizePrefix(cfg.PathPrefix)
	}
	client, err := NewAzureBlobClient(cfg)
	if err != nil {
		return nil, err
	}
	conn := &AzureBlobConnection{
		Client:      client,
		Container:   cfg.Container,
		Prefix:      prefix,
		FilePattern: pattern,
	}
	if mode == "external_datasource" && k.DatasourceID.Valid {
		conn.Datasource = k.DatasourceID.UUID
	} else {
		conn.InlineScope = k.ID
	}
	return conn, nil
}

func loadAzureBlobConfig(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, mode string) (*AzureBlobInlineConfig, error) {
	switch mode {
	case "external_inline":
		opened, err := openInline(k.AzureBlobInlineConfig, k.AzureBlobInlineSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("azure_blob_inline_config: %w", err)
		}
		return ParseAzureBlobInlineConfig(opened)
	case "external_datasource":
		if !k.DatasourceID.Valid {
			return nil, fmt.Errorf("datasource_id required")
		}
		ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID)
		if err != nil {
			return nil, fmt.Errorf("datasource: %w", err)
		}
		kind := strings.ToLower(strings.TrimSpace(ds.Kind))
		if kind != "azure_blob" {
			return nil, fmt.Errorf("datasource kind must be azure_blob")
		}
		raw, err := openedDatasourceConfig(ds.Config, ds.ConfigSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("datasource config: %w", err)
		}
		return ParseAzureBlobInlineConfig(raw)
	default:
		return nil, fmt.Errorf("unsupported azure_blob_connection_mode: %s", mode)
	}
}

// ResolveAzureBlobConnectionFromProbeInput resolves store for probe API (no DB row).
func ResolveAzureBlobConnectionFromProbeInput(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	prefix, filePattern string,
) (*AzureBlobConnection, error) {
	mode = strings.TrimSpace(mode)
	prefix = NormalizePrefix(prefix)
	if filePattern == "" {
		filePattern = "*"
	}
	var cfg *AzureBlobInlineConfig
	switch mode {
	case "external_inline":
		var err error
		cfg, err = ParseAzureBlobInlineConfig(inlineJSON)
		if err != nil {
			return nil, err
		}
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
		cfg, err = ParseAzureBlobInlineConfig(raw)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported azure_blob_connection_mode")
	}
	if prefix == "" {
		prefix = NormalizePrefix(cfg.PathPrefix)
	}
	client, err := NewAzureBlobClient(cfg)
	if err != nil {
		return nil, err
	}
	return &AzureBlobConnection{
		Client:      client,
		Container:   cfg.Container,
		Prefix:      prefix,
		FilePattern: filePattern,
		Datasource:  datasourceID,
	}, nil
}

// OpenAzureBlobInlineConfig merges sealed secrets into public inline JSON.
func OpenAzureBlobInlineConfig(public, enc []byte) ([]byte, error) {
	return openInline(public, enc)
}

// ValidateAzureBlobCreateInput validates create payload fields.
func ValidateAzureBlobCreateInput(
	mode, datasourceID string,
	inlineJSON []byte,
) (pgtype.Text, uuid.NullUUID, []byte, error) {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("azure_blob_connection_mode required")
	}
	switch mode {
	case "external_datasource":
		id, err := uuid.Parse(strings.TrimSpace(datasourceID))
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid datasource_id")
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{UUID: id, Valid: true}, nil, nil
	case "external_inline":
		cfg, err := ParseAzureBlobInlineConfig(inlineJSON)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{}, raw, nil
	default:
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid azure_blob_connection_mode")
	}
}
