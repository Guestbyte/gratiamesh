package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/storage"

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
		if row.BrandingAvatarStorageKey.Valid && row.BrandingAvatarStorageKey.String != "" {
			resp.AvatarStorage = "s3"
		} else {
			resp.AvatarStorage = "database"
		}
	}
	return resp
}

func hasBrandingAvatar(row db.GratiaAppSetting) bool {
	if row.BrandingAvatarStorageKey.Valid && strings.TrimSpace(row.BrandingAvatarStorageKey.String) != "" {
		return true
	}
	if !row.BrandingAvatarMime.Valid || strings.TrimSpace(row.BrandingAvatarMime.String) == "" {
		return false
	}
	return len(row.BrandingAvatarData) > 0
}

func requireAdmin(w http.ResponseWriter, r *http.Request, queries *db.Queries) (db.GratiaUser, bool) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return db.GratiaUser{}, false
	}
	id, err := uuid.Parse(userID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user")
		return db.GratiaUser{}, false
	}
	user, err := queries.GetUserByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "user not found")
		return db.GratiaUser{}, false
	}
	if user.Role != "admin" {
		httpx.WriteError(w, http.StatusForbidden, "admin required")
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
		httpx.WriteError(w, http.StatusInternalServerError, "settings unavailable")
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
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	row, err := queries.GetAppSettings(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "settings unavailable")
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
		HnswEfSearch:          row.HnswEfSearch,
		RateLimitEnabled:      rateEnabled,
		RateLimitPerMinute:    ratePerMin,
		BrandingName:          brandingName,
		BrandingLogoURL:       row.BrandingLogoURL,
		LLMProviderDefaults:   row.LLMProviderDefaults,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/app_settings", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(appSettingsFromRow(updated))
}

func GetBrandingPublic(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	row, err := queries.GetAppSettings(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "branding unavailable")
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
	data, ct, err := loadObjectOrDB(r.Context(), row.BrandingAvatarStorageKey.String, mime, row.BrandingAvatarData)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct != "" {
		mime = ct
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}

func PostBrandingAvatar(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	if err := r.ParseMultipartForm(maxBrandingAvatarBytes + 1024); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid multipart")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "file required")
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, maxBrandingAvatarBytes+1))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "read failed")
		return
	}
	if len(raw) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "empty file")
		return
	}
	if len(raw) > maxBrandingAvatarBytes {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "image too large (max 2 MB)")
		return
	}

	mime, err := detectImageMIME(raw)
	if err != nil {
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}

	ctx := r.Context()
	var row db.GratiaAppSetting
	if storage.Default().Enabled() {
		objectKey := storage.Key(storage.PrefixBranding, "system", "logo"+extForMIME(mime))
		if err := storage.Default().Put(ctx, objectKey, mime, raw); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "storage upload failed")
			return
		}
		prev, _ := queries.GetAppSettings(ctx)
		if prev.BrandingAvatarStorageKey.Valid && prev.BrandingAvatarStorageKey.String != "" {
			_ = storage.Default().Delete(ctx, prev.BrandingAvatarStorageKey.String)
		}
		row, err = queries.SetBrandingAvatarObject(ctx, db.SetBrandingAvatarObjectParams{
			BrandingAvatarMime:       pgtype.Text{String: mime, Valid: true},
			BrandingAvatarStorageKey: pgtype.Text{String: objectKey, Valid: true},
		})
	} else {
		row, err = queries.SetBrandingAvatar(ctx, db.SetBrandingAvatarParams{
			BrandingAvatarMime: pgtype.Text{String: mime, Valid: true},
			BrandingAvatarData: raw,
		})
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/app_settings", err)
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

	ctx := r.Context()
	prev, _ := queries.GetAppSettings(ctx)
	if prev.BrandingAvatarStorageKey.Valid && prev.BrandingAvatarStorageKey.String != "" {
		_ = storage.Default().Delete(ctx, prev.BrandingAvatarStorageKey.String)
	}
	row, err := queries.ClearBrandingAvatarObject(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/app_settings", err)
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
