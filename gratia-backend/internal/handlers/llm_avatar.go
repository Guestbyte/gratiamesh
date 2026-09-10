package handlers

import (
	"encoding/json"
	"io"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/storage"

	"github.com/jackc/pgx/v5/pgtype"
)

// GetLLMAvatar serves LLM avatar bytes from object storage or redirects to
// an external URL. Same contract as GetAgentAvatar.
func GetLLMAvatar(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	llm, err := queries.GetLLMByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if llm.AvatarStorageKey.Valid && llm.AvatarStorageKey.String != "" && storage.Default().Enabled() {
		data, ct, err := storage.Default().Get(ctx, llm.AvatarStorageKey.String)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if ct == "" {
			ct = "image/png"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(data)
		return
	}
	if llm.AvatarURL.Valid && llm.AvatarURL.String != "" && !stringsHasPrefix(llm.AvatarURL.String, "/api/") {
		http.Redirect(w, r, llm.AvatarURL.String, http.StatusFound)
		return
	}
	http.NotFound(w, r)
}

// PostLLMAvatar uploads an LLM avatar image to object storage. Same rules as
// agent avatars: 2 MiB cap, PNG/JPEG/GIF/WebP sniffed from bytes.
func PostLLMAvatar(w http.ResponseWriter, r *http.Request) {
	if !storage.Default().Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage not configured")
		return
	}
	id, ok := parseLLMID(w, r)
	if !ok {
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
	if err != nil || len(raw) == 0 || len(raw) > maxBrandingAvatarBytes {
		httpx.WriteError(w, http.StatusBadRequest, "invalid image")
		return
	}
	mime, err := detectImageMIME(raw)
	if err != nil {
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	if _, gerr := queries.GetLLMByID(ctx, id); gerr != nil {
		http.NotFound(w, r)
		return
	}
	objectKey := storage.Key(storage.PrefixLlms, id.String(), "avatar"+extForMIME(mime))
	if err := storage.Default().Put(ctx, objectKey, mime, raw); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "storage upload failed")
		return
	}
	avatarURL := "/api/v1/llm/" + id.String() + "/avatar"
	llm, err := queries.SetLLMAvatarStorageKey(ctx, db.SetLLMAvatarStorageKeyParams{
		ID:               id,
		AvatarStorageKey: pgtype.Text{String: objectKey, Valid: true},
		AvatarURL:        pgtype.Text{String: avatarURL, Valid: true},
	})
	if err != nil {
		_ = storage.Default().Delete(ctx, objectKey)
		httpx.WriteInternalError(w, "handlers/llm_avatar", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":         llm.ID,
		"avatar_url": llm.AvatarURL.String,
	})
}

// DeleteLLMAvatar removes a stored LLM avatar.
func DeleteLLMAvatar(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	llm, err := queries.GetLLMByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if llm.AvatarStorageKey.Valid && llm.AvatarStorageKey.String != "" {
		_ = storage.Default().Delete(ctx, llm.AvatarStorageKey.String)
	}
	_, _ = queries.ClearLLMAvatarStorageKey(ctx, id)
	w.WriteHeader(http.StatusNoContent)
}
