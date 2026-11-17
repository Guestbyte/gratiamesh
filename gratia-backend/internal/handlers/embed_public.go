package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/metrics"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// EmbedBootstrap GET/POST /api/v1/embed/{channelID}/session
// Public: mints a short-lived guest JWT for the embed shell (same-origin iframe).
func EmbedBootstrap(queries *db.Queries, tokenSvc *auth.TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		channelID, err := uuid.Parse(chi.URLParam(r, "channelID"))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid channel id")
			return
		}
		ch, err := queries.GetAgentChannelByID(r.Context(), channelID)
		if err != nil || ch.Kind != "web_embed" || !ch.Enabled {
			httpx.WriteError(w, http.StatusNotFound, "channel not found")
			return
		}
		if !embedOriginAllowed(r, ch.AllowedOrigins) {
			httpx.WriteError(w, http.StatusForbidden, "origin not allowed")
			return
		}
		agent, err := queries.GetAgentByID(r.Context(), ch.AgentID)
		if err != nil || !agent.Enabled {
			httpx.WriteError(w, http.StatusNotFound, "agent not available")
			return
		}
		if !ch.CreatedBy.Valid {
			httpx.WriteError(w, http.StatusInternalServerError, "channel misconfigured")
			return
		}
		owner, err := queries.GetUserByID(r.Context(), ch.CreatedBy.UUID)
		if err != nil || !owner.Enabled {
			httpx.WriteError(w, http.StatusInternalServerError, "channel owner unavailable")
			return
		}
		token, err := tokenSvc.GenerateEmbedToken(
			owner.ID, owner.Email, owner.Role,
			ch.ID.String(), ch.AgentID.String(),
			time.Hour,
		)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "token mint failed")
			return
		}
		_ = queries.TouchAgentChannelUsed(r.Context(), ch.ID)
		metrics.IncAgentChannel("embed_boot", "web_embed")

		avatarURL := ""
		if agent.AvatarURL.Valid && agent.AvatarURL.String != "" {
			avatarURL = agent.AvatarURL.String
		} else if agent.AvatarStorageKey.Valid && agent.AvatarStorageKey.String != "" {
			avatarURL = "/api/v1/agents/" + agent.ID.String() + "/avatar"
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"access_token":    token,
			"expires_in":      3600,
			"agent_id":        agent.ID.String(),
			"agent_name":      agent.Name,
			"agent_indicator": agent.Indicator,
			"agent_avatar":    avatarURL,
			"welcome_message": ch.WelcomeMessage,
			"channel_id":      ch.ID.String(),
			"channel_name":    ch.Name,
		})
	}
}

// embedOriginAllowed: empty allowlist = any (demo). Non-empty = Origin or Referer host must match.
func embedOriginAllowed(r *http.Request, allow []string) bool {
	if len(allow) == 0 {
		return true
	}
	candidates := []string{}
	if o := strings.TrimSpace(r.Header.Get("Origin")); o != "" {
		candidates = append(candidates, o)
	}
	if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
		if u, err := url.Parse(ref); err == nil && u.Scheme != "" && u.Host != "" {
			candidates = append(candidates, u.Scheme+"://"+u.Host)
		}
	}
	// Same-origin navigation (iframe src on this host) often has no Origin.
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		if r.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	candidates = append(candidates, proto+"://"+host)

	allowed := map[string]struct{}{}
	for _, a := range allow {
		a = strings.ToLower(strings.TrimRight(strings.TrimSpace(a), "/"))
		if a != "" {
			allowed[a] = struct{}{}
		}
	}
	for _, c := range candidates {
		c = strings.ToLower(strings.TrimRight(strings.TrimSpace(c), "/"))
		if _, ok := allowed[c]; ok {
			return true
		}
	}
	return false
}
