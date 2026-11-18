// Package appsettings hosts the pure validation and patch-application logic
// for the global GratiaMesh app settings table.
//
// The HTTP handlers in internal/handlers/app_settings.go used to inline 100+
// lines of clamping and normalisation. Centralising that here keeps the
// handler focused on transport concerns and lets us unit-test the rules
// without spinning an HTTP server.
package appsettings

import "strings"

// Limits accepted by the app_settings columns. Exposed so tests and admin
// tooling can reference the same bounds the API enforces.
const (
	// AppNameMaxLen mirrors the column constraint on branding_name (varchar 128).
	AppNameMaxLen = 128

	DefaultAppName = "GratiaMesh"

	MaxConcurrentUpstreamMin int32 = 1
	MaxConcurrentUpstreamMax int32 = 10000

	// MaxConcurrentJobs is per worker pod (background_jobs runner).
	MaxConcurrentJobsMin     int32 = 1
	MaxConcurrentJobsMax     int32 = 64
	MaxConcurrentJobsDefault int32 = 4

	// JobRetentionDays is how long background_jobs rows are kept (any status).
	JobRetentionDaysMin     int32 = 1
	JobRetentionDaysMax     int32 = 3650
	JobRetentionDaysDefault int32 = 60

	ChunkSizeMin int32 = 64
	ChunkSizeMax int32 = 32000

	ChunkOverlapMin int32 = 0
	ChunkOverlapMax int32 = 8000

	RatePerMinuteMin int32 = 1
	RatePerMinuteMax int32 = 100000

	DashboardStatsHoursMin int32 = 1
	DashboardStatsHoursMax int32 = 720

	// Extraction bounds mirror internal/extraction/limits.go. Kept here so
	// appsettings is the single source of truth for the admin UI.
	ExtractionMaxBytesMin int64 = 1 << 20   // 1 MiB
	ExtractionMaxBytesMax int64 = 500 << 20 // 500 MiB

	// Knowledge download (Graph/Drive → worker RAM before Put). Same bounds as extraction.
	KnowledgeDownloadMaxBytesDefault int64 = 50 << 20 // 50 MiB
	KnowledgeDownloadMaxBytesMin     int64 = 1 << 20
	KnowledgeDownloadMaxBytesMax     int64 = 500 << 20
)

// NormalizeAppName trims whitespace, falls back to DefaultAppName when empty
// and truncates to AppNameMaxLen to respect the DB column width.
func NormalizeAppName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return DefaultAppName
	}
	if len(name) > AppNameMaxLen {
		return name[:AppNameMaxLen]
	}
	return name
}

// NormalizeLogLevel accepts only DEBUG and INFO; everything else is coerced
// to INFO. Matches the previous handler behaviour exactly so existing
// settings never get rejected silently after the refactor.
func NormalizeLogLevel(level string) string {
	lv := strings.ToUpper(strings.TrimSpace(level))
	if lv != "DEBUG" {
		return "INFO"
	}
	return lv
}

// ClampInt32 returns v constrained to [min, max].
func ClampInt32(v, min, max int32) int32 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// ClampInt64 returns v constrained to [min, max].
func ClampInt64(v, min, max int64) int64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// normalizeHnsw keeps the stored value, or the patch when present.
// Zero in the stored row falls back to def so an unset column still matches pgvector defaults.
func normalizeHnsw(current int32, patch *int32, def, min, max int32) int32 {
	n := current
	if patch != nil {
		n = *patch
	}
	if n == 0 {
		return def
	}
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}

// NormalizeJobRetentionDays clamps to [min, max]. Values below the minimum
// (including the zero value before a migration backfill) fall back to the default.
func NormalizeJobRetentionDays(n int32) int32 {
	if n < JobRetentionDaysMin {
		return JobRetentionDaysDefault
	}
	if n > JobRetentionDaysMax {
		return JobRetentionDaysMax
	}
	return n
}

// NormalizeExtractionMode accepts "tika" or "internal". Anything else
// (including empty) coerces to "tika" to keep the API permissive and
// avoid 4xx noise on stale clients.
func NormalizeExtractionMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "internal":
		return "internal"
	case "auto":
		return "auto"
	case "tika":
		return "tika"
	default:
		return "tika"
	}
}
