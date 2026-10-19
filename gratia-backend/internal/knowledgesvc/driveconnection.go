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

// DriveConnection holds resolved service-account credentials for a collection.
type DriveConnection struct {
	ServiceAccount map[string]string
	FolderID       string
	DatasourceID   uuid.UUID // set for external_datasource (for source_uri)
	InlineScopeID  uuid.UUID // knowledge id for external_inline source_uri
}

// ResolveDriveConnection returns credentials for a drive knowledge row.
func ResolveDriveConnection(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (*DriveConnection, error) {
	if k.SourceType != "drive" {
		return nil, fmt.Errorf("knowledge source is not drive")
	}
	mode := strings.TrimSpace(pgText(k.DriveConnectionMode))
	folderID := strings.TrimSpace(pgText(k.DriveFolderID))

	switch mode {
	case "external_inline":
		opened, err := openInline(k.DriveInlineConfig, k.DriveInlineSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("drive_inline_config: %w", err)
		}
		if len(opened) == 0 {
			return nil, fmt.Errorf("missing drive_inline_config")
		}
		sa, err := ParseServiceAccountJSON(opened)
		if err != nil {
			return nil, err
		}
		return &DriveConnection{
			ServiceAccount: sa,
			FolderID:       folderID,
			InlineScopeID:  k.ID,
		}, nil
	case "external_datasource":
		if !k.DatasourceID.Valid {
			return nil, fmt.Errorf("datasource_id required")
		}
		ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID)
		if err != nil {
			return nil, fmt.Errorf("datasource: %w", err)
		}
		if strings.ToLower(strings.TrimSpace(ds.Kind)) != "drive" {
			return nil, fmt.Errorf("datasource kind must be drive")
		}
		raw, err := openInline(ds.Config, ds.ConfigSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("datasource config: %w", err)
		}
		sa, err := ParseServiceAccountJSON(raw)
		if err != nil {
			return nil, err
		}
		return &DriveConnection{
			ServiceAccount: sa,
			FolderID:       folderID,
			DatasourceID:   k.DatasourceID.UUID,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported drive_connection_mode: %s", mode)
	}
}

// ResolveDriveConnectionFromProbeInput resolves credentials for probe API (no DB row).
func ResolveDriveConnectionFromProbeInput(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	folderID string,
) (*DriveConnection, error) {
	mode = strings.TrimSpace(mode)
	folderID = strings.TrimSpace(folderID)
	switch mode {
	case "external_inline":
		var cfg DriveInlineConfig
		if err := json.Unmarshal(inlineJSON, &cfg); err != nil {
			return nil, fmt.Errorf("invalid drive_inline_config: %w", err)
		}
		if err := ValidateServiceAccountJSON(cfg.ServiceAccountJSON); err != nil {
			return nil, err
		}
		return &DriveConnection{
			ServiceAccount: cfg.ServiceAccountJSON,
			FolderID:       folderID,
		}, nil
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
		sa, err := ParseServiceAccountJSON(raw)
		if err != nil {
			return nil, err
		}
		return &DriveConnection{
			ServiceAccount: sa,
			FolderID:       folderID,
			DatasourceID:   datasourceID,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported drive_connection_mode")
	}
}

// ValidateDriveCreateInput validates drive collection create payload.
func ValidateDriveCreateInput(
	mode, datasourceID string,
	inlineJSON []byte,
) (pgtype.Text, uuid.NullUUID, []byte, error) {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("drive_connection_mode required")
	}
	switch mode {
	case "external_datasource":
		id, err := uuid.Parse(strings.TrimSpace(datasourceID))
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid datasource_id")
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{UUID: id, Valid: true}, nil, nil
	case "external_inline":
		if len(inlineJSON) == 0 {
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("drive_inline_config required")
		}
		sa, err := ParseServiceAccountJSON(inlineJSON)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		raw, err := MarshalDriveInlineConfig(sa)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{}, raw, nil
	default:
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid drive_connection_mode")
	}
}

// SourceURIForDriveFile builds stable document source_uri for tombstone/sync.
func SourceURIForDriveFile(conn *DriveConnection, fileID string) string {
	if conn.DatasourceID != uuid.Nil {
		return fmt.Sprintf("drive-datasource:%s:%s", conn.DatasourceID, fileID)
	}
	return fmt.Sprintf("drive-inline:%s:%s", conn.InlineScopeID, fileID)
}
