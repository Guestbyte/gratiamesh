package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// Microsoft365ProbeSample is returned by connection probe endpoints.
type Microsoft365ProbeSample struct {
	SiteID     string   `json:"site_id,omitempty"`
	DriveID    string   `json:"drive_id,omitempty"`
	FolderPath string   `json:"folder_path,omitempty"`
	FileCount  int      `json:"file_count_sample"`
	Truncated  bool     `json:"truncated"`
	FileNames  []string `json:"file_names"`
}

// Microsoft365ProbeResult is the probe API response.
type Microsoft365ProbeResult struct {
	OK      bool                     `json:"ok"`
	Message string                   `json:"message,omitempty"`
	Sample  *Microsoft365ProbeSample `json:"sample,omitempty"`
}

// ProbeMicrosoft365Connection tests Graph access and returns a sample of file names.
func ProbeMicrosoft365Connection(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	folderPath, filePattern string,
	recursive bool,
) (*Microsoft365ProbeResult, error) {
	conn, err := ResolveMicrosoft365ConnectionFromProbeInput(ctx, q, mode, datasourceID, inlineJSON, folderPath, filePattern, recursive)
	if err != nil {
		return &Microsoft365ProbeResult{OK: false, Message: err.Error()}, nil
	}
	client := NewMicrosoft365Client(conn)
	siteID, err := client.ResolveSite(ctx)
	if err != nil {
		return &Microsoft365ProbeResult{OK: false, Message: err.Error()}, nil
	}
	driveID, err := client.ResolveDefaultDrive(ctx, siteID)
	if err != nil {
		return &Microsoft365ProbeResult{OK: false, Message: err.Error()}, nil
	}
	folderID, err := client.ResolveFolder(ctx, driveID, conn.FolderPath)
	if err != nil {
		return &Microsoft365ProbeResult{OK: false, Message: err.Error()}, nil
	}
	page, err := client.ListChildrenPage(ctx, driveID, folderID, "", 20)
	if err != nil {
		return &Microsoft365ProbeResult{OK: false, Message: err.Error()}, nil
	}
	names := make([]string, 0, len(page.Items))
	for _, it := range page.Items {
		if it.IsFolder {
			continue
		}
		if !MatchMicrosoft365FilePattern(it.Name, conn.FilePattern) {
			continue
		}
		if !IsSyncableMicrosoft365Item(it.Name, it.Mime) {
			continue
		}
		names = append(names, it.Name)
	}
	msg := "connected"
	if len(names) == 0 {
		msg = "connected (no indexable files in folder yet)"
	}
	return &Microsoft365ProbeResult{
		OK:      true,
		Message: msg,
		Sample: &Microsoft365ProbeSample{
			SiteID:     siteID,
			DriveID:    driveID,
			FolderPath: conn.FolderPath,
			FileCount:  len(names),
			Truncated:  page.NextLink != "",
			FileNames:  names,
		},
	}, nil
}
