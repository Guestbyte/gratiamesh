package knowledgesvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/oauth2/google"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

const driveReadonlyScope = "https://www.googleapis.com/auth/drive.readonly"

var driveGoogleExport = map[string]struct {
	exportMIME string
	suffix     string
}{
	"application/vnd.google-apps.document":     {"text/plain", ".txt"},
	"application/vnd.google-apps.spreadsheet": {"text/csv", ".csv"},
}

var driveSyncableMIMEs = map[string]bool{
	"application/pdf":                           true,
	"text/plain":                                true,
	"application/json":                          true,
	"text/markdown":                             true,
	"text/x-markdown":                           true,
	"application/vnd.google-apps.document":      true,
	"application/vnd.google-apps.spreadsheet":   true,
}

// DriveFileMeta is a lightweight listing row from Google Drive.
type DriveFileMeta struct {
	ID       string
	Name     string
	MimeType string
	Size     int64
}

// DriveListPage is one page of Drive file listings.
type DriveListPage struct {
	Files         []DriveFileMeta
	NextPageToken string
}

// NewDriveService builds an authenticated Drive API v3 client.
func NewDriveService(ctx context.Context, sa map[string]string) (*drive.Service, error) {
	raw, err := json.Marshal(sa)
	if err != nil {
		return nil, err
	}
	creds, err := google.CredentialsFromJSON(ctx, raw, driveReadonlyScope)
	if err != nil {
		return nil, fmt.Errorf("drive credentials: %w", err)
	}
	return drive.NewService(ctx, option.WithCredentials(creds))
}

func driveListQuery(folderID string) string {
	parts := []string{
		"trashed = false",
		"mimeType != 'application/vnd.google-apps.folder'",
	}
	if fid := strings.TrimSpace(folderID); fid != "" {
		parts = append(parts, fmt.Sprintf("'%s' in parents", fid))
	}
	return strings.Join(parts, " and ")
}

// ListDriveFilesPage lists one page of indexable Drive files.
func ListDriveFilesPage(
	ctx context.Context,
	svc *drive.Service,
	folderID, pageToken string,
	pageSize int64,
) (*DriveListPage, error) {
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 100 {
		pageSize = 100
	}
	call := svc.Files.List().
		Q(driveListQuery(folderID)).
		PageSize(pageSize).
		Fields("nextPageToken, files(id, name, mimeType, size)").
		SupportsAllDrives(true).
		IncludeItemsFromAllDrives(true)
	if pageToken != "" {
		call = call.PageToken(pageToken)
	}
	res, err := call.Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	out := &DriveListPage{NextPageToken: res.NextPageToken}
	for _, f := range res.Files {
		if f == nil || f.Id == "" {
			continue
		}
		meta := DriveFileMeta{
			ID:       f.Id,
			Name:     f.Name,
			MimeType: f.MimeType,
			Size:     f.Size,
		}
		if !isDriveCandidate(meta) {
			continue
		}
		out.Files = append(out.Files, meta)
	}
	return out, nil
}

func isDriveCandidate(meta DriveFileMeta) bool {
	mt := strings.TrimSpace(meta.MimeType)
	if _, ok := driveGoogleExport[mt]; ok {
		return true
	}
	if driveSyncableMIMEs[mt] {
		return true
	}
	nl := strings.ToLower(meta.Name)
	for _, suf := range syncableFileSuffixes {
		if strings.HasSuffix(nl, suf) {
			return true
		}
	}
	return false
}

// DownloadDriveFile returns raw bytes, content-type, and filename for ingest.
func DownloadDriveFile(
	ctx context.Context,
	svc *drive.Service,
	meta DriveFileMeta,
	maxBytes int64,
) ([]byte, string, string, error) {
	if maxBytes <= 0 {
		maxBytes = 50 * 1024 * 1024 // match appsettings.KnowledgeDownloadMaxBytesDefault
	}
	mime := strings.TrimSpace(meta.MimeType)
	if pair, ok := driveGoogleExport[mime]; ok {
		return exportDriveFile(ctx, svc, meta.ID, pair.exportMIME, pair.suffix, meta.Name, maxBytes)
	}
	return getDriveMedia(ctx, svc, meta, maxBytes)
}

func exportDriveFile(
	ctx context.Context,
	svc *drive.Service,
	fileID, exportMIME, suffix, name string,
	maxBytes int64,
) ([]byte, string, string, error) {
	resp, err := svc.Files.Export(fileID, exportMIME).Context(ctx).Download()
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	return readLimited(resp.Body, maxBytes, exportMIME, filenameWithSuffix(name, suffix))
}

func getDriveMedia(
	ctx context.Context,
	svc *drive.Service,
	meta DriveFileMeta,
	maxBytes int64,
) ([]byte, string, string, error) {
	resp, err := svc.Files.Get(meta.ID).Context(ctx).Download()
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	ct := contentTypeForDriveMeta(meta)
	return readLimited(resp.Body, maxBytes, ct, meta.Name)
}

func readLimited(r io.Reader, maxBytes int64, ct, name string) ([]byte, string, string, error) {
	lim := maxBytes + 1
	data, err := io.ReadAll(io.LimitReader(r, lim))
	if err != nil {
		return nil, "", "", err
	}
	if int64(len(data)) > maxBytes {
		return nil, "", "", fmt.Errorf("download exceeds max_bytes (%d)", maxBytes)
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	return data, ct, name, nil
}

func contentTypeForDriveMeta(meta DriveFileMeta) string {
	if mt := strings.TrimSpace(meta.MimeType); mt != "" {
		return mt
	}
	nl := strings.ToLower(meta.Name)
	switch {
	case strings.HasSuffix(nl, ".pdf"):
		return "application/pdf"
	case strings.HasSuffix(nl, ".json"):
		return "application/json"
	case strings.HasSuffix(nl, ".md"), strings.HasSuffix(nl, ".markdown"):
		return "text/markdown"
	case strings.HasSuffix(nl, ".txt"):
		return "text/plain"
	}
	return ""
}

func filenameWithSuffix(name, suffix string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "file"
	}
	if suffix != "" && !strings.HasSuffix(strings.ToLower(name), strings.ToLower(suffix)) {
		base := name
		if i := strings.LastIndex(base, "."); i > 0 {
			base = base[:i]
		}
		name = base + suffix
	}
	if len(name) > 500 {
		ext := ""
		if i := strings.LastIndex(name, "."); i > 0 {
			ext = name[i:]
			if len(ext) > 20 {
				ext = ext[:20]
			}
		}
		name = name[:500-len(ext)] + ext
	}
	return name
}

// IsGoogleNotFound reports 404 from Drive API.
func IsGoogleNotFound(err error) bool {
	var gerr *googleapi.Error
	return errors.As(err, &gerr) && gerr.Code == 404
}
