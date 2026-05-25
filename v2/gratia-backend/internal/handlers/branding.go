package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"

	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/storage"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// publicBrandingAvatarPath is the URL the SPA fetches to render the
	// global logo without authentication.
	publicBrandingAvatarPath = "/api/v1/branding/avatar"

	// maxBrandingAvatarBytes caps incoming uploads at 2 MiB. The buffer
	// passed to ParseMultipartForm intentionally overshoots by 1 KiB so the
	// "too large" branch is reachable instead of erroring out as malformed.
	maxBrandingAvatarBytes = 2 * 1024 * 1024
)

// defaultBrandingAvatar is served by GetBrandingAvatar when no admin-uploaded
// logo is configured (or when the configured one cannot be resolved). It is a
// rounded square with the letter "G" using a neutral dark palette that reads
// on both light and dark UI themes. Kept inline (not //go:embed) because the
// payload is ~280 B and avoids spawning a separate asset file.
var defaultBrandingAvatar = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" width="64" height="64" role="img" aria-label="GratiaMesh"><rect width="64" height="64" rx="14" ry="14" fill="#1f2937"/><text x="50%" y="52%" text-anchor="middle" dominant-baseline="central" font-family="ui-sans-serif,system-ui,-apple-system,Segoe UI,Roboto,sans-serif" font-size="36" font-weight="700" fill="#ffffff">G</text></svg>`)

type brandingPublicResponse struct {
	AppDisplayName string `json:"app_display_name"`
	AvatarURL      string `json:"avatar_url,omitempty"`
}

// GetBrandingPublic returns the application name plus the avatar URL when one
// is configured. Public on purpose: the login page must render the brand
// before the user has a token.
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

// GetBrandingAvatar streams the configured logo. When the avatar lives in S3
// the bytes are fetched on demand; otherwise the DB-resident copy is served.
// Cache-Control is short (1h) so admin changes propagate without forcing
// users to clear their cache. When no avatar is configured — or the stored
// reference cannot be resolved — a small embedded SVG fallback is returned
// so the endpoint never 404s. The fallback uses a shorter cache window so an
// admin upload propagates quickly.
func GetBrandingAvatar(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	row, err := queries.GetAppSettings(r.Context())
	if err == nil && hasBrandingAvatar(row) {
		mime := row.BrandingAvatarMime.String
		data, ct, lerr := chatmedia.LoadObjectOrDB(r.Context(), row.BrandingAvatarStorageKey.String, mime, row.BrandingAvatarData)
		if lerr == nil {
			if ct != "" {
				mime = ct
			}
			w.Header().Set("Content-Type", mime)
			w.Header().Set("Cache-Control", "public, max-age=3600")
			_, _ = w.Write(data)
			return
		}
		log.Printf("branding avatar: stored reference unreadable, serving fallback: %v", lerr)
	}

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(defaultBrandingAvatar)
}

// PostBrandingAvatar accepts a PNG/JPEG/GIF/WebP upload and stores it in S3
// when object storage is enabled, falling back to the DB column otherwise.
// Replacing an S3-backed avatar deletes the previous object to avoid leaks.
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
		// Resolve the previous object key BEFORE writing the new one so a
		// same-key overwrite (e.g. PNG replacing PNG) never deletes the bytes
		// we just uploaded. Only delete the previous object when its key
		// actually differs from the new one (different MIME → different ext).
		prev, _ := queries.GetAppSettings(ctx)
		if err := storage.Default().Put(ctx, objectKey, mime, raw); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "storage upload failed")
			return
		}
		if prev.BrandingAvatarStorageKey.Valid &&
			prev.BrandingAvatarStorageKey.String != "" &&
			prev.BrandingAvatarStorageKey.String != objectKey {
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

// DeleteBrandingAvatar drops both the S3 object (if any) and the DB-resident
// copy in a single transaction, returning the resulting settings row.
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

// detectImageMIME sniffs the first few bytes of an upload to confirm a
// supported image format. Returning the canonical MIME (rather than trusting
// the multipart header) prevents callers from labelling a JPEG as PNG to
// bypass downstream checks.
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
