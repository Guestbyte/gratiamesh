package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// DriveProbeSample is returned by connection probe endpoints.
type DriveProbeSample struct {
	FolderID   string   `json:"folder_id,omitempty"`
	FileCount  int      `json:"file_count_sample"`
	Truncated  bool     `json:"truncated"`
	FileNames  []string `json:"file_names"`
}

// DriveProbeResult is the probe API response.
type DriveProbeResult struct {
	OK      bool              `json:"ok"`
	Message string            `json:"message,omitempty"`
	Sample  *DriveProbeSample `json:"sample,omitempty"`
}

// ProbeDriveConnection tests list access and returns a sample of file names.
func ProbeDriveConnection(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	folderID string,
) (*DriveProbeResult, error) {
	conn, err := ResolveDriveConnectionFromProbeInput(ctx, q, mode, datasourceID, inlineJSON, folderID)
	if err != nil {
		return &DriveProbeResult{OK: false, Message: err.Error()}, nil
	}
	svc, err := NewDriveService(ctx, conn.ServiceAccount)
	if err != nil {
		return &DriveProbeResult{OK: false, Message: err.Error()}, nil
	}
	page, err := ListDriveFilesPage(ctx, svc, conn.FolderID, "", 20)
	if err != nil {
		return &DriveProbeResult{OK: false, Message: err.Error()}, nil
	}
	names := make([]string, 0, len(page.Files))
	for _, f := range page.Files {
		names = append(names, f.Name)
	}
	msg := "connected"
	if len(names) == 0 {
		msg = "connected (no indexable files in folder yet)"
	}
	truncated := page.NextPageToken != ""
	return &DriveProbeResult{
		OK:      true,
		Message: msg,
		Sample: &DriveProbeSample{
			FolderID:  conn.FolderID,
			FileCount: len(names),
			Truncated: truncated,
			FileNames: names,
		},
	}, nil
}
