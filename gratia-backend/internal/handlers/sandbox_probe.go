package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/tools"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// sandboxProber decouples the probe handlers from the MCP client internals;
// tests inject a fake via sandboxProberOverride.
type sandboxProber interface {
	ProbeMCP(ctx context.Context, url string, timeout time.Duration) error
}

type toolsSandboxProber struct{}

func (toolsSandboxProber) ProbeMCP(ctx context.Context, url string, timeout time.Duration) error {
	return tools.ProbeMCPServer(ctx, url, timeout)
}

// sandboxProberOverride lets tests swap the prober (nil restores the default).
var sandboxProberOverride sandboxProber

func currentSandboxProber() sandboxProber {
	if sandboxProberOverride != nil {
		return sandboxProberOverride
	}
	return toolsSandboxProber{}
}

const sandboxProbeTimeout = 5 * time.Second

// sandboxProbeResult is the probe outcome returned to the admin UI and stored
// under config.probe in the sandbox row.
type sandboxProbeResult struct {
	URL       string `json:"url"`
	Reachable bool   `json:"reachable"`
	LatencyMs int64  `json:"latency_ms"`
	LastCheck string `json:"last_checked"`
	Error     string `json:"error,omitempty"`
}

type probeURLRequest struct {
	URL string `json:"url"`
}

// ProbeSandboxURL probes an MCP URL without persisting anything. Used by the
// "New sandbox (remote URL)" form before the sandbox exists.
// POST /api/v1/sandboxes/probe-url
func ProbeSandboxURL(w http.ResponseWriter, r *http.Request) {
	var req probeURLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.URL) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "url required")
		return
	}
	writeSandboxProbeJSON(w, runSandboxProbe(r.Context(), strings.TrimSpace(req.URL)))
}

// ProbeSandbox probes the sandbox's remote MCP URL (internal_base_url) and
// persists the result (reachable/unreachable + last_checked) in config.probe.
// POST /api/v1/sandboxes/{id}/probe
func ProbeSandbox(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	if !sandbox.InternalBaseURL.Valid || strings.TrimSpace(sandbox.InternalBaseURL.String) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "sandbox has no remote URL (internal_base_url)")
		return
	}
	result := runSandboxProbe(ctx, sandbox.InternalBaseURL.String)
	updated, err := q.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID:              sandbox.ID,
		Name:            sandbox.Name,
		RuntimeLanguage: sandbox.RuntimeLanguage,
		Status:          sandbox.Status,
		MCPServerID:     sandbox.MCPServerID,
		InternalBaseURL: sandbox.InternalBaseURL,
		Config:          mergeSandboxProbeConfig(sandbox.Config, result),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_probe", err)
		return
	}
	responseSandbox := newSandboxResponse(updated)
	if responseSandbox.InternalBaseURL.Valid {
		responseSandbox.InternalBaseURL = pgtype.Text{
			String: tools.SanitizeMCPProbeURL(responseSandbox.InternalBaseURL.String),
			Valid:  true,
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"probe":   result,
		"sandbox": responseSandbox,
	})
}

func runSandboxProbe(ctx context.Context, rawURL string) sandboxProbeResult {
	target := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	start := time.Now()
	err := currentSandboxProber().ProbeMCP(ctx, target, sandboxProbeTimeout)
	result := sandboxProbeResult{
		URL:       tools.SanitizeMCPProbeURL(target),
		Reachable: err == nil,
		LatencyMs: time.Since(start).Milliseconds(),
		LastCheck: time.Now().UTC().Format(time.RFC3339),
	}
	if err != nil {
		// Never persist or return transport/server error text: probes target
		// admin-supplied URLs, and error strings can contain embedded credentials.
		result.Error = "MCP initialize probe failed; auth-required remote endpoints cannot be probed without a safe per-endpoint credential design."
	}
	return result
}

// mergeSandboxProbeConfig stores the probe state under config.probe without
// touching any other config keys.
func mergeSandboxProbeConfig(config []byte, result sandboxProbeResult) []byte {
	base := map[string]interface{}{}
	if len(config) > 0 {
		_ = json.Unmarshal(config, &base)
	}
	base["probe"] = result
	merged, err := json.Marshal(base)
	if err != nil {
		return config
	}
	return merged
}

// SandboxProbeFromConfig reads the stored probe state from a sandbox config
// (nil when the sandbox has never been probed).
func SandboxProbeFromConfig(config []byte) *sandboxProbeResult {
	var base struct {
		Probe *sandboxProbeResult `json:"probe"`
	}
	if len(config) == 0 || json.Unmarshal(config, &base) != nil || base.Probe == nil {
		return nil
	}
	return base.Probe
}

func writeSandboxProbeJSON(w http.ResponseWriter, result sandboxProbeResult) {
	// An unreachable target is reported in-band (200 + reachable=false) so the
	// UI can display the failure instead of a generic HTTP error.
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"probe": result})
}
