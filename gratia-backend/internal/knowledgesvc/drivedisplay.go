package knowledgesvc

import (
	"context"
	"strings"

	"gratia/internal/db"
)

// DriveDisplayLocation is connection summary for UI (no credentials).
type DriveDisplayLocation struct {
	Mode       string `json:"mode"`
	FolderID   string `json:"folder_id,omitempty"`
	Datasource string `json:"datasource_name,omitempty"`
}

// DriveDisplayLocationFor returns resolved folder and mode for list/detail UI.
func DriveDisplayLocationFor(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) DriveDisplayLocation {
	if k.SourceType != "drive" {
		return DriveDisplayLocation{}
	}
	mode := strings.TrimSpace(pgText(k.DriveConnectionMode))
	folder := strings.TrimSpace(pgText(k.DriveFolderID))
	out := DriveDisplayLocation{Mode: mode, FolderID: folder}
	if k.DatasourceID.Valid && q != nil {
		ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID)
		if err == nil {
			out.Datasource = ds.Name
		}
	}
	return out
}
