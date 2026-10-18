package dataagent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// duckDBExternalAccessEnabled is fail-closed: file-backed sources require an
// explicit operator opt-in and a separate source-root allowlist.
const (
	duckDBExternalAccessEnv = "DUCKDB_ENABLE_EXTERNAL_ACCESS"
	duckDBSourcePathEnv     = "DUCKDB_SOURCE_PATH"
)

func duckDBExternalAccessEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(duckDBExternalAccessEnv)), "true")
}

func validateDuckDBFileSource(sourcePath string) (string, error) {
	if !duckDBExternalAccessEnabled() {
		return "", fmt.Errorf("duckdb: external file access is disabled")
	}
	return resolveDuckDBSourcePath(sourcePath, os.Getenv(duckDBSourcePathEnv))
}

// resolveDuckDBSourcePath canonicalizes a source file and confines it to the
// operator-configured root, including after symlink resolution.
func resolveDuckDBSourcePath(sourcePath, sourceRoot string) (string, error) {
	sourcePath = strings.TrimSpace(sourcePath)
	sourceRoot = strings.TrimSpace(sourceRoot)
	if sourcePath == "" || sourceRoot == "" {
		return "", fmt.Errorf("duckdb: source_path and DUCKDB_SOURCE_PATH are required")
	}
	if strings.Contains(sourcePath, "://") {
		return "", fmt.Errorf("duckdb: source path must be a local file")
	}

	rootAbs, err := filepath.Abs(sourceRoot)
	if err != nil {
		return "", fmt.Errorf("duckdb: invalid source root")
	}
	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", fmt.Errorf("duckdb: source root unavailable")
	}
	rootInfo, err := os.Stat(rootReal)
	if err != nil || !rootInfo.IsDir() {
		return "", fmt.Errorf("duckdb: source root must be a directory")
	}

	candidate := sourcePath
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(rootReal, candidate)
	}
	candidateAbs, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("duckdb: invalid source path")
	}
	candidateReal, err := filepath.EvalSymlinks(candidateAbs)
	if err != nil {
		return "", fmt.Errorf("duckdb: source file unavailable")
	}
	rel, err := filepath.Rel(rootReal, candidateReal)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("duckdb: source path escapes configured root")
	}
	info, err := os.Stat(candidateReal)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("duckdb: source must be a regular file")
	}
	return candidateReal, nil
}
