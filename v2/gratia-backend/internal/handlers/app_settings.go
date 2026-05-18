package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	publicBrandingAvatarPath = "/api/v1/branding/avatar"
	maxBrandingAvatarBytes   = 2 * 1024 * 1024
)

// AppSettingsResponse mirrors v1 field names used by the settings UI.
type AppSettingsResponse struct {
	AppDisplayName        string `json:"app_display_name"`
	ApplicationLogLevel   string `json:"application_log_level"`
	MaxConcurrentUpstream int32  `json:"max_concurrent_upstream"`
	DefaultChunkSize      int32  `json:"default_chunk_size"`
	DefaultChunkOverlap   int32  `json:"default_chunk_overlap"`
	RateLimitEnabled      bool   `json:"rate_limit_enabled"`
	RateLimitPerMinute    int32  `json:"rate_limit_per_minute"`
	AvatarURL             string `json:"avatar_url,omitempty"`
	AvatarStorage         string `json:"avatar_storage,omitempty"`
}

type appSettingsPatch struct {
	AppDisplayName        *string `json:"app_display_name"`
	ApplicationLogLevel   *string `json:"application_log_level"`
	MaxConcurrentUpstream *int32  `json:"max_concurrent_upstream"`
	DefaultChunkSize      *int32  `json:"default_chunk_size"`
	DefaultChunkOverlap   *int32  `json:"default_chunk_overlap"`
	RateLimitEnabled      *bool   `json:"rate_limit_enabled"`
	RateLimitPerMinute    *int32  `json:"rate_limit_per_minute"`
}

type brandingPublicResponse struct {
	AppDisplayName string `json:"app_display_name"`
	AvatarURL      string `json:"avatar_url,omitempty"`
}

func appSettingsFromRow(row db.GratiaAppSetting) AppSettingsResponse {
	name := "GratiaMesh"
	if row.BrandingName.Valid && strings.TrimSpace(row.BrandingName.String) != "" {
		name = strings.TrimSpace(row.BrandingName.String)
	}
	resp := AppSettingsResponse{
		AppDisplayName:        name,
		ApplicationLogLevel:   row.LogLevel,
		MaxConcurrentUpstream: row.MaxConcurrentUpstream,
		DefaultChunkSize:      row.DefaultChunkSize,
		DefaultChunkOverlap:   row.DefaultChunkOverlap,
		RateLimitEnabled:      row.RateLimitEnabled,
		RateLimitPerMinute:    row.RateLimitPerMinute,
	}
	if hasBrandingAvatar(row) {
		resp.AvatarURL = publicBrandingAvatarPath
		resp.AvatarStorage = "database"
	}
	return resp
}

func hasBrandingAvatar(row db.GratiaAppSetting) bool {
	if !row.BrandingAvatarMime.Valid || strings.TrimSpace(row.BrandingAvatarMime.String) == "" {
		return false
	}
	return len(row.BrandingAvatarData) > 0
}

func requireAdmin(w http.ResponseWriter, r *http.Request, queries *db.Queries) (db.GratiaUser, bool) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return db.GratiaUser{}, false
	}
	id, err := uuid.Parse(userID)
	if err != nil {
		http.Error(w, `{"error":"invalid user"}`, http.StatusBadRequest)
		return db.GratiaUser{}, false
	}
	user, err := queries.GetUserByID(r.Context(), id)
	if err != nil {
		http.Error(w, `{"error":"user not found"}`, http.StatusUnauthorized)
		return db.GratiaUser{}, false
	}
	if user.Role != "admin" {
		http.Error(w, `{"error":"admin required"}`, http.StatusForbidden)
		return db.GratiaUser{}, false
	}
	return user, true
}

func GetAppSettings(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	row, err := queries.GetAppSettings(r.Context())
	if err != nil {
		http.Error(w, `{"error":"settings unavailable"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(appSettingsFromRow(row))
}

func PatchAppSettings(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	var patch appSettingsPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}

	row, err := queries.GetAppSettings(r.Context())
	if err != nil {
		http.Error(w, `{"error":"settings unavailable"}`, http.StatusInternalServerError)
		return
	}

	brandingName := row.BrandingName
	if patch.AppDisplayName != nil {
		name := strings.TrimSpace(*patch.AppDisplayName)
		if name == "" {
			name = "GratiaMesh"
		}
		if len(name) > 128 {
			name = name[:128]
		}
		brandingName = pgtype.Text{String: name, Valid: true}
	}

	logLevel := row.LogLevel
	if patch.ApplicationLogLevel != nil {
		lv := strings.ToUpper(strings.TrimSpace(*patch.ApplicationLogLevel))
		if lv != "DEBUG" {
			lv = "INFO"
		}
		logLevel = lv
	}

	maxUpstream := row.MaxConcurrentUpstream
	if patch.MaxConcurrentUpstream != nil {
		v := *patch.MaxConcurrentUpstream
		if v < 1 {
			v = 1
		}
		if v > 10000 {
			v = 10000
		}
		maxUpstream = v
	}

	chunkSize := row.DefaultChunkSize
	if patch.DefaultChunkSize != nil {
		v := *patch.DefaultChunkSize
		if v < 64 {
			v = 64
		}
		if v > 32000 {
			v = 32000
		}
		chunkSize = v
	}

	chunkOverlap := row.DefaultChunkOverlap
	if patch.DefaultChunkOverlap != nil {
		v := *patch.DefaultChunkOverlap
		if v < 0 {
			v = 0
		}
		if v > 8000 {
			v = 8000
		}
		chunkOverlap = v
	}

	rateEnabled := row.RateLimitEnabled
	if patch.RateLimitEnabled != nil {
		rateEnabled = *patch.RateLimitEnabled
	}

	ratePerMin := row.RateLimitPerMinute
	if patch.RateLimitPerMinute != nil {
		v := *patch.RateLimitPerMinute
		if v < 1 {
			v = 1
		}
		if v > 100000 {
			v = 100000
		}
		ratePerMin = v
	}

	updated, err := queries.UpdateAppSettings(r.Context(), db.UpdateAppSettingsParams{
		CurrentEmbeddingModel: row.CurrentEmbeddingModel,
		PendingEmbeddingModel: row.PendingEmbeddingModel,
		LogLevel:              logLevel,
		MaxConcurrentUpstream: maxUpstream,
		DefaultChunkSize:      chunkSize,
		DefaultChunkOverlap:   chunkOverlap,
		HnswM:                 row.HnswM,
		HnswEfConstruction:    row.HnswEfConstruction,
		HnswEfSearch:            row.HnswEfSearch,
		RateLimitEnabled:        rateEnabled,
		RateLimitPerMinute:      ratePerMin,
		BrandingName:            brandingName,
		BrandingLogoUrl:         row.BrandingLogoUrl,
		LlmProviderDefaults:     row.LlmProviderDefaults,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(appSettingsFromRow(updated))
}

func GetBrandingPublic(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	row, err := queries.GetAppSettings(r.Context())
	if err != nil {
		http.Error(w, `{"error":"branding unavailable"}`, http.StatusInternalServerError)
		return
	}
	resp := brandingPublicResponse{AppDisplayName: appSettingsFromRow(row).AppDisplayName}
	if hasBrandingAvatar(row) {
		resp.AvatarURL = publicBrandingAvatarPath
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func GetBrandingAvatar(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	row, err := queries.GetAppSettings(r.Context())
	if err != nil || !hasBrandingAvatar(row) {
		http.NotFound(w, r)
		return
	}
	mime := row.BrandingAvatarMime.String
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(row.BrandingAvatarData)
}

func PostBrandingAvatar(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	if err := r.ParseMultipartForm(maxBrandingAvatarBytes + 1024); err != nil {
		http.Error(w, `{"error":"invalid multipart"}`, http.StatusBadRequest)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, `{"error":"file required"}`, http.StatusBadRequest)
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, maxBrandingAvatarBytes+1))
	if err != nil {
		http.Error(w, `{"error":"read failed"}`, http.StatusBadRequest)
		return
	}
	if len(raw) == 0 {
		http.Error(w, `{"error":"empty file"}`, http.StatusBadRequest)
		return
	}
	if len(raw) > maxBrandingAvatarBytes {
		http.Error(w, `{"error":"image too large (max 2 MB)"}`, http.StatusRequestEntityTooLarge)
		return
	}

	mime, err := detectImageMIME(raw)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}

	row, err := queries.SetBrandingAvatar(r.Context(), db.SetBrandingAvatarParams{
		BrandingAvatarMime:  pgtype.Text{String: mime, Valid: true},
		BrandingAvatarData: raw,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(appSettingsFromRow(row))
}

func DeleteBrandingAvatar(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	row, err := queries.ClearBrandingAvatar(r.Context())
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(appSettingsFromRow(row))
}

func detectImageMIME(data []byte) (string, error) {
	if len(data) < 12 {
		return "", errInvalidImage
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png", nil
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "image/jpeg", nil
	}
	if len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return "image/gif", nil
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp", nil
	}
	return "", errInvalidImage
}

var errInvalidImage = &imageFormatError{}

type imageFormatError struct{}

func (e *imageFormatError) Error() string {
	return "unsupported format (use PNG, JPEG, GIF or WebP)"
}
