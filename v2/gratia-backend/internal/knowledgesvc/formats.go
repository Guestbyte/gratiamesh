package knowledgesvc

import "strings"

// syncableFileSuffixes lists object keys ingested during S3 prefix sync.
var syncableFileSuffixes = []string{
	".txt", ".md", ".markdown", ".pdf", ".json", ".html", ".htm", ".docx",
}

// uploadFileSuffixes lists extensions accepted for direct file uploads.
var uploadFileSuffixes = []string{
	".txt", ".md", ".markdown", ".pdf", ".docx", ".doc", ".html", ".htm", ".json",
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
