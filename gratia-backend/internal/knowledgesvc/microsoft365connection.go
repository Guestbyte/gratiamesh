package knowledgesvc

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Microsoft365Connection holds resolved credentials for Graph API calls.
type Microsoft365Connection struct {
	TenantID      string
	ClientID      string
	ClientSecret  string
	SiteHostname  string
	SitePath      string
	FolderPath    string
	FilePattern   string
	Recursive     bool
	DatasourceID  uuid.UUID
	InlineScopeID uuid.UUID
}

// ResolveMicrosoft365Connection loads credentials from a knowledge row.
func ResolveMicrosoft365Connection(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (*Microsoft365Connection, error) {
	if k.SourceType != "microsoft365" {
		return nil, fmt.Errorf("knowledge source is not microsoft365")
	}
	mode := strings.TrimSpace(pgText(k.Microsoft365ConnectionMode))
	conn := &Microsoft365Connection{
		FolderPath:  strings.TrimSpace(pgText(k.Microsoft365FolderPath)),
		FilePattern: k.Microsoft365FilePattern,
		Recursive:   k.Microsoft365Recursive,
	}
	if conn.FilePattern == "" {
		conn.FilePattern = "*"
	}

	switch mode {
	case "external_inline":
		opened, err := openInline(k.Microsoft365InlineConfig, k.Microsoft365InlineSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("microsoft365_inline_config: %w", err)
		}
		cfg, err := ParseMicrosoft365InlineConfig(opened)
		if err != nil {
			return nil, err
		}
		conn.TenantID = cfg.TenantID
		conn.ClientID = cfg.ClientID
		conn.ClientSecret = cfg.ClientSecret
		conn.SiteHostname = cfg.SiteHostname
		conn.SitePath = cfg.SitePath
		conn.InlineScopeID = k.ID
	case "external_datasource":
		if !k.DatasourceID.Valid {
			return nil, fmt.Errorf("datasource_id required")
		}
		ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID)
		if err != nil {
			return nil, fmt.Errorf("datasource: %w", err)
		}
		if strings.ToLower(strings.TrimSpace(ds.Kind)) != "microsoft365" {
			return nil, fmt.Errorf("datasource kind must be microsoft365")
		}
		raw, err := openedDatasourceConfig(ds.Config, ds.ConfigSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("datasource config: %w", err)
		}
		cfg, err := ParseMicrosoft365InlineConfig(raw)
		if err != nil {
			return nil, err
		}
		conn.TenantID = cfg.TenantID
		conn.ClientID = cfg.ClientID
		conn.ClientSecret = cfg.ClientSecret
		conn.SiteHostname = cfg.SiteHostname
		conn.SitePath = cfg.SitePath
		conn.DatasourceID = k.DatasourceID.UUID
	default:
		return nil, fmt.Errorf("unsupported microsoft365_connection_mode: %s", mode)
	}
	return conn, nil
}

// ResolveMicrosoft365ConnectionFromProbeInput resolves credentials for probe API.
func ResolveMicrosoft365ConnectionFromProbeInput(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	folderPath, filePattern string,
	recursive bool,
) (*Microsoft365Connection, error) {
	mode = strings.TrimSpace(mode)
	conn := &Microsoft365Connection{
		FolderPath:  strings.TrimSpace(folderPath),
		FilePattern: strings.TrimSpace(filePattern),
		Recursive:   recursive,
	}
	if conn.FilePattern == "" {
		conn.FilePattern = "*"
	}
	switch mode {
	case "external_inline":
		var cfg Microsoft365InlineConfig
		if err := json.Unmarshal(inlineJSON, &cfg); err != nil {
			return nil, fmt.Errorf("invalid microsoft365_inline_config: %w", err)
		}
		if err := ValidateMicrosoft365InlineConfig(&cfg); err != nil {
			return nil, err
		}
		conn.TenantID = cfg.TenantID
		conn.ClientID = cfg.ClientID
		conn.ClientSecret = cfg.ClientSecret
		conn.SiteHostname = cfg.SiteHostname
		conn.SitePath = cfg.SitePath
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
		cfg, err := ParseMicrosoft365InlineConfig(raw)
		if err != nil {
			return nil, err
		}
		conn.TenantID = cfg.TenantID
		conn.ClientID = cfg.ClientID
		conn.ClientSecret = cfg.ClientSecret
		conn.SiteHostname = cfg.SiteHostname
		conn.SitePath = cfg.SitePath
		conn.DatasourceID = datasourceID
	default:
		return nil, fmt.Errorf("unsupported microsoft365_connection_mode")
	}
	return conn, nil
}

// ValidateMicrosoft365CreateInput validates create payload fields.
func ValidateMicrosoft365CreateInput(
	mode, datasourceID string,
	inlineJSON []byte,
) (pgtype.Text, uuid.NullUUID, []byte, error) {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("microsoft365_connection_mode required")
	}
	switch mode {
	case "external_datasource":
		id, err := uuid.Parse(strings.TrimSpace(datasourceID))
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid datasource_id")
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{UUID: id, Valid: true}, nil, nil
	case "external_inline":
		cfg, err := ParseMicrosoft365InlineConfig(inlineJSON)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		raw, err := MarshalMicrosoft365InlineConfig(cfg)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{}, raw, nil
	default:
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid microsoft365_connection_mode")
	}
}

// SourceURIForMicrosoft365File builds stable document source_uri.
func SourceURIForMicrosoft365File(conn *Microsoft365Connection, itemID string) string {
	if conn.DatasourceID != uuid.Nil {
		return fmt.Sprintf("microsoft365-datasource:%s:%s", conn.DatasourceID, itemID)
	}
	return fmt.Sprintf("microsoft365-inline:%s:%s", conn.InlineScopeID, itemID)
}

func microsoft365ItemIDFromURI(uri string) string {
	parts := strings.Split(uri, ":")
	if len(parts) < 3 {
		return ""
	}
	return parts[len(parts)-1]
}
