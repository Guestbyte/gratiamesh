package appsettings

import "gratia/internal/db"

// ResolveKnowledgeDownloadMaxBytes returns the per-file remote download cap.
func ResolveKnowledgeDownloadMaxBytes(row db.GratiaAppSetting) int64 {
	v := row.KnowledgeDownloadMaxBytes
	if v <= 0 {
		return KnowledgeDownloadMaxBytesDefault
	}
	if v < KnowledgeDownloadMaxBytesMin {
		return KnowledgeDownloadMaxBytesMin
	}
	if v > KnowledgeDownloadMaxBytesMax {
		return KnowledgeDownloadMaxBytesMax
	}
	return v
}
