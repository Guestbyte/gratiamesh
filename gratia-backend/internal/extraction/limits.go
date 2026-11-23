package extraction

import (
	"gratia/internal/db"
)

// ExtractionMaxBytes bounds and defaults. Bounded to keep admins from
// accidentally disabling uploads (Min) or exhausting worker memory (Max).
const (
	MinMaxBytes     int64 = 1 << 20   // 1 MiB
	DefaultMaxBytes int64 = 50 << 20  // 50 MiB
	MaxMaxBytes     int64 = 500 << 20 // 500 MiB
)

// ResolveMaxBytes returns the configured extraction_max_bytes from the
// singleton app_settings row, clamped to [MinMaxBytes, MaxMaxBytes]. A
// zero or negative row yields DefaultMaxBytes — this keeps ingest from
// silently rejecting files when settings haven't been seeded yet.
func ResolveMaxBytes(row db.GratiaAppSetting) int64 {
	v := row.ExtractionMaxBytes
	if v <= 0 {
		return DefaultMaxBytes
	}
	if v < MinMaxBytes {
		return MinMaxBytes
	}
	if v > MaxMaxBytes {
		return MaxMaxBytes
	}
	return v
}
