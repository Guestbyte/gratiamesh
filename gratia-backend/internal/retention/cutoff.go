// Package retention decides which rows a purge may delete.
// Zero days means keep the data: shipping the setting must not erase
// existing chats, usage, audit, or exports.
package retention

import "time"

const MaxDays int32 = 3650

// ClampDays limits a retention window to 0..3650. Negative values become 0 (keep).
func ClampDays(days int32) int32 {
	if days < 0 {
		return 0
	}
	if days > MaxDays {
		return MaxDays
	}
	return days
}

// Cutoff returns the exclusive upper bound for rows to delete.
// ok is false when days is 0, which means the caller must not delete.
func Cutoff(now time.Time, days int32) (time.Time, bool) {
	days = ClampDays(days)
	if days == 0 {
		return time.Time{}, false
	}
	return now.UTC().AddDate(0, 0, -int(days)), true
}
