package handlers

import (
	"encoding/json"
	"io"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// GetAgentAvatar serves agent avatar bytes from object storage or redirects to external URL.
// The platform assistant (gratia-assistant) is special-cased: its avatar is the
// Grati mascot by definition, so the embedded default is served instead of any
// stored image (covers pre-lock legacy uploads too).
func GetAgentAvatar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	agent, err := queries.GetAgentByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// Platform assistant → always the Grati mascot, regardless of any
	// stored avatar (pre-lock legacy uploads must not leak through).
	if agent.Indicator == assistantAgentIndicator {
		w.Header().Set("Content-Type", defaultBrandingAvatarMIME)
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(defaultBrandingAvatar)
		return
	}
	if agent.AvatarStorageKey.Valid && agent.AvatarStorageKey.String != "" && storage.Default().Enabled() {
		data, ct, err := storage.Default().Get(ctx, agent.AvatarStorageKey.String)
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
	if agent.AvatarURL.Valid && agent.AvatarURL.String != "" && !stringsHasPrefix(agent.AvatarURL.String, "/api/") {
		http.Redirect(w, r, agent.AvatarURL.String, http.StatusFound)
		return
	}
	http.NotFound(w, r)
}

func stringsHasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

// assistantAgentIndicator is the canonical indicator of the platform
// assistant agent (platformassist.Indicator). Its avatar is the Grati
// mascot and cannot be replaced or removed.
const assistantAgentIndicator = "gratia-assistant"

// PostAgentAvatar uploads an agent avatar image to object storage.
func PostAgentAvatar(w http.ResponseWriter, r *http.Request) {
	if !storage.Default().Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage not configured")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	agent, err := queries.GetAgentByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if agent.Indicator == assistantAgentIndicator {
		httpx.WriteError(w, http.StatusForbidden, "the GratiaMesh Assistant avatar is the Grati mascot and cannot be changed")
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

	objectKey := storage.Key(storage.PrefixAgents, id.String(), "avatar"+extForMIME(mime))
	if err := storage.Default().Put(ctx, objectKey, mime, raw); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "storage upload failed")
		return
	}
	avatarURL := "/api/v1/agents/" + id.String() + "/avatar"
	agent, err = queries.SetAgentAvatarStorageKey(ctx, db.SetAgentAvatarStorageKeyParams{
		ID:               id,
		AvatarStorageKey: pgtype.Text{String: objectKey, Valid: true},
		AvatarURL:        pgtype.Text{String: avatarURL, Valid: true},
	})
	if err != nil {
		_ = storage.Default().Delete(ctx, objectKey)
		httpx.WriteInternalError(w, "handlers/agent_avatar", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":         agent.ID,
		"avatar_url": agent.AvatarURL.String,
	})
}

// DeleteAgentAvatar removes a stored agent avatar. Refused for the platform
// assistant: its avatar is the Grati mascot by definition.
func DeleteAgentAvatar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	agent, err := queries.GetAgentByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if agent.Indicator == assistantAgentIndicator {
		httpx.WriteError(w, http.StatusForbidden, "the GratiaMesh Assistant avatar is the Grati mascot and cannot be changed")
		return
	}
	if agent.AvatarStorageKey.Valid && agent.AvatarStorageKey.String != "" {
		_ = storage.Default().Delete(ctx, agent.AvatarStorageKey.String)
	}
	_, _ = queries.ClearAgentAvatarStorageKey(ctx, id)
	w.WriteHeader(http.StatusNoContent)
}

func extForMIME(mime string) string {
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	default:
		return ".png"
	}
}
