package handlers

import (
	"encoding/json"
	"time"
)

const maxSandboxCommandSourceVersions = 3

// sandboxCommandSourceVersion is one archived source snapshot (newest first in the array).
// Version is a sequential source-history counter (1, 2, 3…), independent of the
// command row's version column (which increments on every metadata update).
type sandboxCommandSourceVersion struct {
	Version    int32     `json:"version"`
	SourceCode string    `json:"sourceCode"`
	SavedAt    time.Time `json:"savedAt"`
}

func parseSandboxCommandSourceVersions(raw []byte) []sandboxCommandSourceVersion {
	if len(raw) == 0 {
		return nil
	}
	var out []sandboxCommandSourceVersion
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func encodeSandboxCommandSourceVersions(versions []sandboxCommandSourceVersion) []byte {
	if len(versions) == 0 {
		return []byte("[]")
	}
	b, err := json.Marshal(versions)
	if err != nil {
		return []byte("[]")
	}
	return b
}

func nextSandboxCommandSourceHistoryVersion(hist []sandboxCommandSourceVersion) int32 {
	var max int32
	for _, h := range hist {
		if h.Version > max {
			max = h.Version
		}
	}
	return max + 1
}

// appendSandboxCommandSourceVersion prepends the outgoing source when it changed,
// keeping at most maxSandboxCommandSourceVersions entries (newest first).
// Archived entries are numbered 1, 2, 3… in source-history order (not the row version).
func appendSandboxCommandSourceVersion(existing []byte, previousSource, nextSource string, now time.Time) []byte {
	if previousSource == nextSource {
		if len(existing) == 0 {
			return []byte("[]")
		}
		return existing
	}
	hist := parseSandboxCommandSourceVersions(existing)
	entry := sandboxCommandSourceVersion{
		Version:    nextSandboxCommandSourceHistoryVersion(hist),
		SourceCode: previousSource,
		SavedAt:    now.UTC(),
	}
	hist = append([]sandboxCommandSourceVersion{entry}, hist...)
	if len(hist) > maxSandboxCommandSourceVersions {
		hist = hist[:maxSandboxCommandSourceVersions]
	}
	return encodeSandboxCommandSourceVersions(hist)
}
