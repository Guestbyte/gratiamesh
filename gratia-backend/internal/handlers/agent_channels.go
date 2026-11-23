package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/metrics"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type agentChannelDTO struct {
	ID             string   `json:"id"`
	AgentID        string   `json:"agent_id"`
	Kind           string   `json:"kind"`
	Name           string   `json:"name"`
	Enabled        bool     `json:"enabled"`
	KeyPrefix      string   `json:"key_prefix,omitempty"`
	AllowedOrigins []string `json:"allowed_origins"`
	WelcomeMessage string   `json:"welcome_message"`
	EmbedURL       string   `json:"embed_url,omitempty"`
	IframeSnippet  string   `json:"iframe_snippet,omitempty"`
	LastUsedAt     string   `json:"last_used_at,omitempty"`
	CreatedAt      string   `json:"created_at"`
}

func channelToDTO(ch db.GratiaAgentChannel, r *http.Request) agentChannelDTO {
	dto := agentChannelDTO{
		ID:             ch.ID.String(),
		AgentID:        ch.AgentID.String(),
		Kind:           ch.Kind,
		Name:           ch.Name,
		Enabled:        ch.Enabled,
		KeyPrefix:      ch.KeyPrefix,
		AllowedOrigins: ch.AllowedOrigins,
		WelcomeMessage: ch.WelcomeMessage,
		CreatedAt:      ch.CreatedAt.Time.UTC().Format(time.RFC3339),
	}
	if ch.AllowedOrigins == nil {
		dto.AllowedOrigins = []string{}
	}
	if ch.LastUsedAt.Valid {
		dto.LastUsedAt = ch.LastUsedAt.Time.UTC().Format(time.RFC3339)
	}
	if ch.Kind == "web_embed" {
		base := publicBaseURL(r)
		dto.EmbedURL = base + "/embed/" + ch.ID.String()
		dto.IframeSnippet = `<iframe src="` + dto.EmbedURL + `" title="` + htmlAttr(ch.Name) + `" style="width:100%;min-height:560px;border:0;border-radius:12px;" allow="clipboard-write" loading="lazy"></iframe>`
	}
	return dto
}

func publicBaseURL(r *http.Request) string {
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		if r.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	return proto + "://" + host
}

func htmlAttr(s string) string {
	s = strings.ReplaceAll(s, `"`, "")
	s = strings.ReplaceAll(s, "<", "")
	s = strings.ReplaceAll(s, ">", "")
	if s == "" {
		return "GratiaMesh agent"
	}
	return s
}

func normalizeOrigins(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]struct{}{}
	for _, o := range in {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		o = strings.TrimRight(o, "/")
		key := strings.ToLower(o)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, o)
	}
	return out
}

// ListAgentChannels GET /api/v1/agents/{id}/channels
func ListAgentChannels(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	queries := db.New(db.Pool)
	if _, err := queries.GetAgentByID(r.Context(), agentID); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "agent not found")
		return
	}
	rows, err := queries.ListAgentChannelsByAgent(r.Context(), agentID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list channels failed")
		return
	}
	out := make([]agentChannelDTO, 0, len(rows))
	for _, ch := range rows {
		out = append(out, channelToDTO(ch, r))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"channels": out})
}

type createAgentChannelRequest struct {
	Kind           string   `json:"kind"`
	Name           string   `json:"name"`
	AllowedOrigins []string `json:"allowed_origins"`
	WelcomeMessage string   `json:"welcome_message"`
}

// CreateAgentChannel POST /api/v1/agents/{id}/channels
func CreateAgentChannel(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	var req createAgentChannelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	kind := strings.TrimSpace(req.Kind)
	if kind != "api" && kind != "web_embed" {
		httpx.WriteError(w, http.StatusBadRequest, "kind must be api or web_embed")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		if kind == "api" {
			name = "API"
		} else {
			name = "Web embed"
		}
	}
	userIDStr, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	queries := db.New(db.Pool)
	if _, err := queries.GetAgentByID(r.Context(), agentID); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "agent not found")
		return
	}

	params := db.CreateAgentChannelParams{
		AgentID:        agentID,
		Kind:           kind,
		Name:           name,
		Enabled:        true,
		AllowedOrigins: normalizeOrigins(req.AllowedOrigins),
		WelcomeMessage: strings.TrimSpace(req.WelcomeMessage),
		CreatedBy:      uuid.NullUUID{UUID: userID, Valid: true},
	}

	var plainKey string
	if kind == "api" {
		plain, hash, prefix, err := auth.GenerateChannelAPIKey()
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "key generation failed")
			return
		}
		plainKey = plain
		params.KeyHash = pgtype.Text{String: hash, Valid: true}
		params.KeyPrefix = prefix
	}

	ch, err := queries.CreateAgentChannel(r.Context(), params)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "create channel failed")
		return
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action: "create", ResourceType: "agent_channel",
		ResourceID: ch.ID.String(), ResourceName: ch.Name,
		Summary: "created agent " + kind + " channel",
		Detail:  map[string]any{"kind": kind, "agent_id": agentID.String()},
	})
	metrics.IncAgentChannel("create", kind)
	dto := channelToDTO(ch, r)
	resp := map[string]any{"channel": dto}
	if plainKey != "" {
		resp["api_key"] = plainKey
	}
	httpx.WriteJSON(w, http.StatusCreated, resp)
}

type patchAgentChannelRequest struct {
	Name           *string   `json:"name"`
	Enabled        *bool     `json:"enabled"`
	AllowedOrigins *[]string `json:"allowed_origins"`
	WelcomeMessage *string   `json:"welcome_message"`
}

// UpdateAgentChannel PATCH /api/v1/agents/{id}/channels/{channelID}
func UpdateAgentChannel(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	channelID, err := uuid.Parse(chi.URLParam(r, "channelID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid channel id")
		return
	}
	var req patchAgentChannelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	queries := db.New(db.Pool)
	ch, err := queries.GetAgentChannelByID(r.Context(), channelID)
	if err != nil || ch.AgentID != agentID {
		httpx.WriteError(w, http.StatusNotFound, "channel not found")
		return
	}
	name := ch.Name
	enabled := ch.Enabled
	origins := ch.AllowedOrigins
	welcome := ch.WelcomeMessage
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if req.AllowedOrigins != nil {
		origins = normalizeOrigins(*req.AllowedOrigins)
	}
	if req.WelcomeMessage != nil {
		welcome = strings.TrimSpace(*req.WelcomeMessage)
	}
	updated, err := queries.UpdateAgentChannel(r.Context(), db.UpdateAgentChannelParams{
		ID:             channelID,
		Name:           name,
		Enabled:        enabled,
		AllowedOrigins: origins,
		WelcomeMessage: welcome,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "update failed")
		return
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action: "update", ResourceType: "agent_channel",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "updated agent channel",
		Detail:  map[string]any{"kind": updated.Kind, "enabled": updated.Enabled},
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"channel": channelToDTO(updated, r)})
}

// RotateAgentChannelKey POST /api/v1/agents/{id}/channels/{channelID}/rotate-key
func RotateAgentChannelKey(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	channelID, err := uuid.Parse(chi.URLParam(r, "channelID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid channel id")
		return
	}
	queries := db.New(db.Pool)
	ch, err := queries.GetAgentChannelByID(r.Context(), channelID)
	if err != nil || ch.AgentID != agentID {
		httpx.WriteError(w, http.StatusNotFound, "channel not found")
		return
	}
	if ch.Kind != "api" {
		httpx.WriteError(w, http.StatusBadRequest, "only api channels have keys")
		return
	}
	plain, hash, prefix, err := auth.GenerateChannelAPIKey()
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "key generation failed")
		return
	}
	updated, err := queries.SetAgentChannelKey(r.Context(), db.SetAgentChannelKeyParams{
		ID:        channelID,
		KeyHash:   pgtype.Text{String: hash, Valid: true},
		KeyPrefix: prefix,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "rotate failed")
		return
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action: "rotate_secret", ResourceType: "agent_channel",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "rotated agent API channel key",
	})
	metrics.IncAgentChannel("rotate", "api")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"channel": channelToDTO(updated, r),
		"api_key": plain,
	})
}

// DeleteAgentChannel DELETE /api/v1/agents/{id}/channels/{channelID}
func DeleteAgentChannel(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	channelID, err := uuid.Parse(chi.URLParam(r, "channelID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid channel id")
		return
	}
	queries := db.New(db.Pool)
	ch, err := queries.GetAgentChannelByID(r.Context(), channelID)
	if err != nil || ch.AgentID != agentID {
		httpx.WriteError(w, http.StatusNotFound, "channel not found")
		return
	}
	if err := queries.DeleteAgentChannel(r.Context(), channelID); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "delete failed")
		return
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action: "delete", ResourceType: "agent_channel",
		ResourceID: ch.ID.String(), ResourceName: ch.Name,
		Summary: "deleted agent channel",
		Detail:  map[string]any{"kind": ch.Kind},
	})
	metrics.IncAgentChannel("delete", ch.Kind)
	w.WriteHeader(http.StatusNoContent)
}
