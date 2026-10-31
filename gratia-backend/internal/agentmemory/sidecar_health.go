package agentmemory

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// SidecarHealth is returned by GET /admin/memory/health and after PATCH settings.
type SidecarHealth struct {
	Reachable      bool   `json:"sidecar_reachable"`
	AdminOK        bool   `json:"sidecar_admin_ok"`
	RuntimeState   string `json:"sidecar_runtime_state,omitempty"`
	StartError     string `json:"sidecar_start_error,omitempty"`
	ProbeError     string `json:"sidecar_probe_error,omitempty"`
}

// ProbeSidecar checks HTTP reachability and optional /admin/status with root token.
func ProbeSidecar(ctx context.Context, cfg RuntimeConfig) SidecarHealth {
	out := SidecarHealth{}
	base := strings.TrimRight(strings.TrimSpace(cfg.BackendURL), "/")
	if base == "" {
		base = DefaultBackendURL()
	}
	client := &http.Client{Timeout: 8 * time.Second}

	// ai-memory exposes MCP; unauthenticated POST returns 401 when up.
	mcpURL := MCPURL(base)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, mcpURL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	if err != nil {
		out.ProbeError = err.Error()
		return out
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		out.ProbeError = err.Error()
		return out
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
	resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusBadRequest {
		out.Reachable = true
	} else if resp.StatusCode >= 200 && resp.StatusCode < 500 {
		out.Reachable = true
	}

	token, err := RootToken(cfg)
	if err != nil || token == "" {
		return out
	}
	for _, path := range []string{"/admin/status", "/health"} {
		adminReq, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			continue
		}
		adminReq.Header.Set("Authorization", "Bearer "+token)
		adminReq.Header.Set("Accept", "application/json")
		adminResp, err := client.Do(adminReq)
		if err != nil {
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(adminResp.Body, 512))
		adminResp.Body.Close()
		if adminResp.StatusCode >= 200 && adminResp.StatusCode < 300 {
			out.AdminOK = true
			return out
		}
		if adminResp.StatusCode != http.StatusNotFound && adminResp.StatusCode != http.StatusUnauthorized {
			out.ProbeError = fmt.Sprintf("%s HTTP %d", path, adminResp.StatusCode)
			return out
		}
	}
	return out
}
