package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/extraction"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
)

// ExtractionCapabilitiesResponse summarises what the in-process extraction
// stack can and cannot do, plus the current global mode and the active
// max_bytes. The UI calls this once per page load so admins can see at a
// glance whether Tika is reachable before toggling the global mode.
type ExtractionCapabilitiesResponse struct {
	GlobalMode         string   `json:"global_mode"`
	MaxBytes           int64    `json:"max_bytes"`
	TikaReachable      bool     `json:"tika_reachable"`
	InternalContentTypes []string `json:"internal_content_types"`
	TikaContentTypes     []string `json:"tika_content_types"`
}

// GetExtractionCapabilities returns the current capabilities. Admin-only
// because internal_content_types is meaningless to read-only users (and
// callers that want the global mode can read it from /app-settings).
func GetExtractionCapabilities(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}

	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "settings unavailable")
		return
	}

	registry := knowledgesvc.DefaultRegistry()
	internalTypes := registry.SupportedContentTypes(extraction.ModeInternal)
	tikaTypes := registry.SupportedContentTypes(extraction.ModeTika)

	tikaReachable := true
	if err := knowledgesvc.EnsureModeAvailable(ctx, extraction.ModeTika); err != nil {
		tikaReachable = false
	}

	resp := ExtractionCapabilitiesResponse{
		GlobalMode:            settings.ExtractionMode,
		MaxBytes:              extraction.ResolveMaxBytes(settings),
		TikaReachable:         tikaReachable,
		InternalContentTypes:  internalTypes,
		TikaContentTypes:      tikaTypes,
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}