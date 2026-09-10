package knowledgesvc

import (
	"strings"

	"gratia/internal/db"
	"gratia/internal/extraction"
)

// ResolveOCREnabled decides whether Bifrost vision OCR should run for a document.
// jobSkipOCR is set by sync workers when the per-sync image budget is exhausted.
// Day budget is enforced at Bifrost call sites (not here) to avoid double-counting.
func ResolveOCREnabled(k db.GratiaKnowledge, globalEnabled bool, cfg extraction.OCRConfig, fileName, sourceURI string, jobSkipOCR bool) (enabled bool, reason string) {
	cfg = extraction.DefaultOCRConfig(cfg)

	switch strings.ToLower(strings.TrimSpace(k.ExtractionOcrMode)) {
	case "off":
		return false, extraction.OCRSkipDisabled
	case "on":
		globalEnabled = true
	case "inherit", "":
		// keep globalEnabled
	default:
		// unknown → inherit
	}

	if !globalEnabled {
		return false, extraction.OCRSkipDisabled
	}
	if jobSkipOCR {
		return false, extraction.OCRSkipJobFlag
	}
	if extraction.PathMatchesSkipGlob(fileName, cfg.SkipGlobs) || extraction.PathMatchesSkipGlob(sourceURI, cfg.SkipGlobs) {
		return false, extraction.OCRSkipGlob
	}
	return true, ""
}
