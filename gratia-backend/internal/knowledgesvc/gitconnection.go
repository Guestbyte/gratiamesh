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

// GitConnection holds resolved repo credentials for a collection.
type GitConnection struct {
	Config         GitRepoConfig
	PathPrefix     string
	Branch         string
	DatasourceID   uuid.UUID
	InlineScopeID  uuid.UUID
}

// ResolveGitConnection returns credentials for a git knowledge row.
func ResolveGitConnection(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (*GitConnection, error) {
	if k.SourceType != "git" {
		return nil, fmt.Errorf("knowledge source is not git")
	}
	mode := strings.TrimSpace(pgText(k.GitConnectionMode))
	pathPrefix := NormalizePrefix(pgText(k.GitPathPrefix))
	branch := strings.TrimSpace(pgText(k.GitBranch))

	switch mode {
	case "external_inline":
		opened, err := openInline(k.GitInlineConfig, k.GitInlineSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("git_inline_config: %w", err)
		}
		if len(opened) == 0 {
			return nil, fmt.Errorf("missing git_inline_config")
		}
		cfg, err := ParseGitRepoConfig(opened)
		if err != nil {
			return nil, err
		}
		return &GitConnection{
			Config:        cfg,
			PathPrefix:    pathPrefix,
			Branch:        branch,
			InlineScopeID: k.ID,
		}, nil
	case "external_datasource":
		if !k.DatasourceID.Valid {
			return nil, fmt.Errorf("datasource_id required")
		}
		ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID)
		if err != nil {
			return nil, fmt.Errorf("datasource: %w", err)
		}
		if strings.ToLower(strings.TrimSpace(ds.Kind)) != "git" {
			return nil, fmt.Errorf("datasource kind must be git")
		}
		raw, err := openedDatasourceConfig(ds.Config, ds.ConfigSecretEnc)
		if err != nil {
			return nil, fmt.Errorf("datasource config: %w", err)
		}
		cfg, err := ParseGitRepoConfig(raw)
		if err != nil {
			return nil, err
		}
		return &GitConnection{
			Config:       cfg,
			PathPrefix:   pathPrefix,
			Branch:       branch,
			DatasourceID: k.DatasourceID.UUID,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported git_connection_mode: %s", mode)
	}
}

// ResolveGitConnectionFromProbeInput resolves credentials for probe API (no DB row).
func ResolveGitConnectionFromProbeInput(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	pathPrefix, branch string,
) (*GitConnection, error) {
	mode = strings.TrimSpace(mode)
	pathPrefix = NormalizePrefix(pathPrefix)
	branch = strings.TrimSpace(branch)
	switch mode {
	case "external_inline":
		cfg, err := ParseGitRepoConfig(inlineJSON)
		if err != nil {
			return nil, err
		}
		return &GitConnection{Config: cfg, PathPrefix: pathPrefix, Branch: branch}, nil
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
		cfg, err := ParseGitRepoConfig(raw)
		if err != nil {
			return nil, err
		}
		return &GitConnection{
			Config:       cfg,
			PathPrefix:   pathPrefix,
			Branch:       branch,
			DatasourceID: datasourceID,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported git_connection_mode")
	}
}

// ValidateGitCreateInput validates git collection create payload.
func ValidateGitCreateInput(
	mode, datasourceID string,
	inlineJSON []byte,
) (pgtype.Text, uuid.NullUUID, []byte, error) {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("git_connection_mode required")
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
			return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("git_inline_config required")
		}
		cfg, err := ParseGitRepoConfig(inlineJSON)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			return pgtype.Text{}, uuid.NullUUID{}, nil, err
		}
		return pgtype.Text{String: mode, Valid: true}, uuid.NullUUID{}, raw, nil
	default:
		return pgtype.Text{}, uuid.NullUUID{}, nil, fmt.Errorf("invalid git_connection_mode")
	}
}

// SourceURIForGitPath builds stable document source_uri for tombstone/sync.
func SourceURIForGitPath(conn *GitConnection, relPath string) string {
	relPath = strings.TrimPrefix(strings.ReplaceAll(relPath, "\\", "/"), "/")
	if conn.DatasourceID != uuid.Nil {
		return fmt.Sprintf("git-datasource:%s:%s", conn.DatasourceID, relPath)
	}
	return fmt.Sprintf("git-inline:%s:%s", conn.InlineScopeID, relPath)
}

func gitPathFromURI(uri string) string {
	parts := strings.SplitN(uri, ":", 3)
	if len(parts) < 3 {
		return ""
	}
	return parts[2]
}

// MergeGitInlineConfig merges PAT updates (empty PAT keeps previous).
func MergeGitInlineConfig(current, patch []byte) ([]byte, error) {
	var cur, upd map[string]any
	if err := json.Unmarshal(current, &cur); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(patch, &upd); err != nil {
		return nil, err
	}
	for k, v := range upd {
		if k == "user_pat" {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
		}
		cur[k] = v
	}
	return json.Marshal(cur)
}
