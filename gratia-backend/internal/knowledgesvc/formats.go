package knowledgesvc

import "strings"

// syncableFileSuffixes lists object keys ingested during S3 prefix sync
// (also used by SharePoint / Drive / Git via isSyncableKey).
var syncableFileSuffixes = []string{
	".txt", ".md", ".markdown", ".pdf", ".json", ".html", ".htm",
	".docx", ".pptx", ".xlsx", ".csv", ".yaml", ".yml", ".xml", ".ndjson",
	".png", ".jpg", ".jpeg", ".webp", ".gif",
}

// uploadFileSuffixes lists extensions accepted for direct file uploads.
var uploadFileSuffixes = []string{
	".txt", ".md", ".markdown", ".pdf", ".docx", ".doc", ".pptx", ".xlsx",
	".html", ".htm", ".json", ".csv", ".yaml", ".yml", ".xml",
	".png", ".jpg", ".jpeg", ".webp", ".gif",
}

// SyncableFileSuffixes returns extensions synced from S3 prefixes.
func SyncableFileSuffixes() []string {
	return append([]string(nil), syncableFileSuffixes...)
}

// UploadFileSuffixes returns extensions recommended for file-upload collections.
func UploadFileSuffixes() []string {
	return append([]string(nil), uploadFileSuffixes...)
}

// IsSyncableKey reports whether an S3 object key should be ingested.
func IsSyncableKey(key string) bool {
	return isSyncableKey(key)
}

func isSyncableKey(key string) bool {
	kl := strings.ToLower(key)
	for _, suf := range syncableFileSuffixes {
		if strings.HasSuffix(kl, suf) {
			return true
		}
	}
	return false
}
