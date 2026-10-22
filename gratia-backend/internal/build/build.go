package build

import (
	"os"
	"runtime"
	"strings"
)

// Injected at build time via -ldflags.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// Info returns the version metadata.
func Info() map[string]string {
	return map[string]string{
		"version":    Version,
		"commit":     Commit,
		"build_date": BuildDate,
		"go_version": runtime.Version(),
	}
}

// ReleaseVersion is the semver shown in the UI and /api/v1/version.
// GRATIA_VERSION and APP_VERSION override the value baked in by ldflags.
func ReleaseVersion() string {
	for _, key := range []string{"GRATIA_VERSION", "APP_VERSION"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	if v := strings.TrimSpace(Version); v != "" && v != "unknown" {
		return v
	}
	return "dev"
}

// ReleaseCommit is the git SHA baked into the binary, unless GIT_SHA or
// GIT_COMMIT overrides it. Empty when the build did not record a commit.
func ReleaseCommit() string {
	for _, key := range []string{"GIT_SHA", "GIT_COMMIT"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	v := strings.TrimSpace(Commit)
	if v == "" || v == "unknown" {
		return ""
	}
	return v
}
