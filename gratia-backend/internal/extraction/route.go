package extraction

import (
	"path/filepath"
	"strings"
)

// ModeAuto routes each document to ModeInternal or ModeTika by MIME/extension.
// Defined in extractor.go with ModeTika/ModeInternal.

const (
	SkipReasonTikaDisabledUnsupportedMIME = "tika_disabled_unsupported_mime"
	SkipReasonOCRRequiredButDisabled      = "ocr_required_but_disabled"
	SkipReasonOCRRequiredScannedPDF       = "ocr_required_scanned_pdf"
)

const (
	// minPDFUsefulChars is the absolute floor after CleanText for "useful" PDF text (D23).
	minPDFUsefulChars = 150
)

// MinPDFUsefulChars exports the PDF poverty threshold for knowledgesvc cascade.
func MinPDFUsefulChars() int { return minPDFUsefulChars }

// InternalCapable reports whether mode=auto should prefer the in-process stack.
// Legacy .doc is never internal (prefer Tika / skip when Tika off).
func InternalCapable(contentType, fileName string, reg Registry) bool {
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext == ".doc" {
		return false
	}
	ct := normalizeContentType(contentType)
	if ct == "" || ct == "application/octet-stream" {
		// Extension fallback for unresolved MIME.
		switch ext {
		case ".pdf", ".docx", ".pptx", ".xlsx",
			".txt", ".md", ".markdown", ".html", ".htm",
			".csv", ".json", ".ndjson", ".yaml", ".yml", ".xml",
			".png", ".jpg", ".jpeg", ".webp", ".gif":
			return true
		default:
			return false
		}
	}
	if reg == nil {
		return false
	}
	_, ok := reg.ForContentType(ct, ModeInternal)
	return ok
}

// RouteAuto returns ModeInternal or ModeTika for one document under mode=auto.
func RouteAuto(contentType, fileName string, reg Registry) Mode {
	if InternalCapable(contentType, fileName, reg) {
		return ModeInternal
	}
	return ModeTika
}
