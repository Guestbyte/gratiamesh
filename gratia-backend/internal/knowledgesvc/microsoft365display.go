package knowledgesvc

import (
	"context"
	"encoding/json"
	"strings"

	"gratia/internal/db"
)

// Microsoft365DisplayLocation is connection summary for UI (no credentials).
type Microsoft365DisplayLocation struct {
	Mode         string `json:"mode"`
	FolderPath   string `json:"folder_path,omitempty"`
	FilePattern  string `json:"file_pattern,omitempty"`
	Recursive    bool   `json:"recursive"`
	SiteHostname string `json:"site_hostname,omitempty"`
	SitePath     string `json:"site_path,omitempty"`
	Datasource   string `json:"datasource_name,omitempty"`
}

// Microsoft365DisplayLocationFor returns resolved settings for list/detail UI.
func Microsoft365DisplayLocationFor(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) Microsoft365DisplayLocation {
	if k.SourceType != "microsoft365" {
		return Microsoft365DisplayLocation{}
	}
	out := Microsoft365DisplayLocation{
		Mode:        strings.TrimSpace(pgText(k.Microsoft365ConnectionMode)),
		FolderPath:  strings.TrimSpace(pgText(k.Microsoft365FolderPath)),
		FilePattern: k.Microsoft365FilePattern,
		Recursive:   k.Microsoft365Recursive,
	}
	if out.FilePattern == "" {
		out.FilePattern = "*"
	}
	if len(k.Microsoft365InlineConfig) > 0 {
		var cfg Microsoft365InlineConfig
		if err := json.Unmarshal(k.Microsoft365InlineConfig, &cfg); err == nil {
			out.SiteHostname = cfg.SiteHostname
			out.SitePath = cfg.SitePath
		}
	}
	if k.DatasourceID.Valid && q != nil {
		ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID)
		if err == nil {
			out.Datasource = ds.Name
		}
	}
	return out
}
