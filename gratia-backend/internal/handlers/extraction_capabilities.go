package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/extraction"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
)

// ExtractionCapabilitiesResponse summarises what the in-process extraction
// stack can and cannot do, plus OCR readiness for Fase 3.
type ExtractionCapabilitiesResponse struct {
	GlobalMode               string              `json:"global_mode"`
	Modes                    []string            `json:"modes"`
	MaxBytes                 int64               `json:"max_bytes"`
	TikaReachable            bool                `json:"tika_reachable"`
	TikaState                string              `json:"tika_state"`
	InternalContentTypes     []string            `json:"internal_content_types"`
	AutoInternalContentTypes []string            `json:"auto_internal_content_types"`
	TikaContentTypes         []string            `json:"tika_content_types"`
	AutoNote                 string              `json:"auto_note,omitempty"`
	OCREnabled               bool                `json:"ocr_enabled"`
	OCRReady                 bool                `json:"ocr_ready"`
	OCRLLMID                 string              `json:"ocr_llm_id,omitempty"`
	VisionLLMs               []map[string]string `json:"vision_llms,omitempty"`
}

// GetExtractionCapabilities returns the current capabilities. Admin-only.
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
	tikaState := string(knowledgesvc.ProbeTikaState(ctx))
	if tikaState != string(knowledgesvc.TikaOK) {
		tikaReachable = false
	}

	visionLLMs := listVisionCapableLLMs(ctx, q)
	ocrLLM := ""
	ocrReady := false
	if settings.ExtractionOcrLLMID.Valid {
		ocrLLM = settings.ExtractionOcrLLMID.UUID.String()
		for _, v := range visionLLMs {
			if v["id"] == ocrLLM {
				ocrReady = true
				break
			}
		}
	}

	resp := ExtractionCapabilitiesResponse{
		GlobalMode:               settings.ExtractionMode,
		Modes:                    []string{"tika", "internal", "auto"},
		MaxBytes:                 extraction.ResolveMaxBytes(settings),
		TikaReachable:            tikaReachable,
		TikaState:                tikaState,
		InternalContentTypes:     internalTypes,
		AutoInternalContentTypes: internalTypes,
		TikaContentTypes:         tikaTypes,
		AutoNote:                 "Documents whose MIME is not in auto_internal_content_types use Tika when mode=auto; without Tika they are skipped",
		OCREnabled:               settings.ExtractionOcrEnabled,
		OCRReady:                 ocrReady && settings.ExtractionOcrEnabled,
		OCRLLMID:                 ocrLLM,
		VisionLLMs:               visionLLMs,
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func listVisionCapableLLMs(ctx context.Context, q *db.Queries) []map[string]string {
	llms, err := q.ListLLMs(ctx)
	if err != nil {
		return nil
	}
	out := make([]map[string]string, 0)
	for _, llm := range llms {
		if !llm.Enabled {
			continue
		}
		name := strings.ToLower(llm.Name + " " + llm.ModelName + " " + llm.Provider)
		// Heuristic: models/providers commonly used for vision. Admins can
		// still pick any chat LLM; OCR will fail soft with a warning if the
		// upstream rejects images.
		if !(strings.Contains(name, "vision") ||
			strings.Contains(name, "gpt-4o") ||
			strings.Contains(name, "gpt-4.1") ||
			strings.Contains(name, "claude-3") ||
			strings.Contains(name, "claude-4") ||
			strings.Contains(name, "gemini") ||
			strings.Contains(name, "minimax") ||
			strings.Contains(name, "qwen") ||
			strings.Contains(name, "llava") ||
			strings.Contains(name, "pixtral") ||
			strings.Contains(name, "flash")) {
			continue
		}
		// Skip pure embedding models.
		if strings.Contains(name, "embed") {
			continue
		}
		out = append(out, map[string]string{
			"id":       llm.ID.String(),
			"name":     llm.Name,
			"provider": llm.Provider,
			"model":    llm.ModelName,
		})
	}
	return out
}
