package azuresearch

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// AzureSearchConnection holds resolved Search / KB retrieve credentials.
type AzureSearchConnection struct {
	Config        *AzureSearchInlineConfig
	DatasourceID  uuid.UUID
	InlineScopeID uuid.UUID
}

// ResolveAzureSearchConnection loads credentials from a knowledge row.
func ResolveAzureSearchConnection(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (*AzureSearchConnection, error) {
	if k.SourceType != "azure_ai_search" {
		return nil, fmt.Errorf("knowledge source is not azure_ai_search")
	}
	mode := strings.TrimSpace(pgText(k.AzureSearchConnectionMode))
	conn := &AzureSearchConnection{}

	switch mode {
	case "external_inline":
		opened, err := openInline(k.AzureSearchInlineConfig, k.AzureSearchInlineSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("azure_search_inline_config: %w", err)
		}
		cfg, err := ParseAzureSearchInlineConfig(opened)
		if err != nil {
			return nil, err
		}
		conn.Config = cfg
		conn.InlineScopeID = k.ID
	case "external_datasource":
		if !k.DatasourceID.Valid {
			return nil, fmt.Errorf("datasource_id required")
		}
		ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID)
		if err != nil {
			return nil, fmt.Errorf("datasource: %w", err)
		}
		if strings.ToLower(strings.TrimSpace(ds.Kind)) != "azure_ai_search" {
			return nil, fmt.Errorf("datasource kind must be azure_ai_search")
		}
		raw, err := openedDatasourceConfig(ds.Config, ds.ConfigSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("datasource config: %w", err)
		}
		cfg, err := ParseAzureSearchInlineConfig(raw)
		if err != nil {
			return nil, err
		}
		conn.Config = cfg
		conn.DatasourceID = k.DatasourceID.UUID
	default:
		return nil, fmt.Errorf("unsupported azure_search_connection_mode: %s", mode)
	}
	return conn, nil
}

// ResolveAzureSearchConnectionFromProbeInput resolves credentials for probe API.
func ResolveAzureSearchConnectionFromProbeInput(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
) (*AzureSearchConnection, error) {
	mode = strings.TrimSpace(mode)
	conn := &AzureSearchConnection{}
	switch mode {
	case "external_inline":
		cfg, err := ParseAzureSearchInlineConfig(inlineJSON)
		if err != nil {
			return nil, err
		}
		conn.Config = cfg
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
		cfg, err := ParseAzureSearchInlineConfig(raw)
		if err != nil {
			return nil, err
		}
		conn.Config = cfg
		conn.DatasourceID = datasourceID
	default:
		return nil, fmt.Errorf("unsupported azure_search_connection_mode")
	}
	return conn, nil
}

// ValidateAzureSearchCreateInput validates create payload fields.
func ValidateAzureSearchCreateInput(
	mode, datasourceID string,
	inlineJSON []byte,
) (pgtype.Text, uuid.NullUUID, []byte, error) {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("azure_search_connection_mode required")
	}
	switch mode {
	case "external_datasource":
		id, err := uuid.Parse(strings.TrimSpace(datasourceID))
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid datasource_id")
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{UUID: id, Valid: true}, nil, nil
	case "external_inline":
		cfg, err := ParseAzureSearchInlineConfig(inlineJSON)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		raw, err := MarshalAzureSearchInlineConfig(cfg)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{}, raw, nil
	default:
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid azure_search_connection_mode")
	}
}
