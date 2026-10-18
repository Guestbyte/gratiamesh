package agentmemory

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type httpProvisioner struct {
	baseURL   string
	rootToken string
	client    *http.Client
}

func (h *httpProvisioner) clientOrDefault() *http.Client {
	if h.client != nil {
		return h.client
	}
	return &http.Client{Timeout: 2 * time.Minute}
}

func (h *httpProvisioner) adminURL(path string) string {
	base := strings.TrimRight(h.baseURL, "/")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

func (h *httpProvisioner) doJSON(ctx context.Context, method, path string, body interface{}, out interface{}) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, h.adminURL(path), rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+h.rootToken)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := h.clientOrDefault().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if msg == "" {
			msg = resp.Status
		}
		return fmt.Errorf("%s %s: %s", method, path, msg)
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (h *httpProvisioner) EnsureMemoryProject(ctx context.Context, workspace, project string) error {
	writeBody := map[string]interface{}{
		"workspace": workspace,
		"project":   project,
		"path":      "_gratia_provision.md",
		"body":      "GratiaMesh shared memory scope (auto-created).",
		"tier":      "semantic",
		"tags":      []string{},
		"pinned":    false,
	}
	if err := h.doJSON(ctx, http.MethodPost, "/admin/write-page", writeBody, nil); err != nil {
		return fmt.Errorf("write-page: %w", err)
	}
	accessBody := map[string]string{
		"workspace": workspace,
		"project":   project,
		"mode":      "restricted",
	}
	if err := h.doJSON(ctx, http.MethodPost, "/admin/projects/access", accessBody, nil); err != nil {
		return fmt.Errorf("project access: %w", err)
	}
	return nil
}

func (h *httpProvisioner) EnsureAgentCredential(ctx context.Context, principal string) (string, error) {
	principal = strings.TrimSpace(principal)
	if principal == "" {
		return "", fmt.Errorf("empty principal")
	}
	_ = h.doJSON(ctx, http.MethodPost, "/admin/users", map[string]interface{}{
		"username": principal,
	}, nil)

	var resp struct {
		Token string `json:"token"`
	}
	if err := h.doJSON(ctx, http.MethodPost, "/admin/api-credentials", map[string]string{
		"username": principal,
		"label":    "gratia",
	}, &resp); err != nil {
		return "", fmt.Errorf("api-credentials: %w", err)
	}
	key := extractAIMKey(resp.Token)
	if key == "" {
		return "", fmt.Errorf("could not parse aim_ key from admin response")
	}
	return key, nil
}

func (h *httpProvisioner) GrantProject(ctx context.Context, principal, workspace, project, level string) error {
	path := fmt.Sprintf("/admin/users/%s/grant", url.PathEscape(principal))
	body := map[string]string{
		"workspace": workspace,
		"project":   project,
		"level":     level,
	}
	if err := h.doJSON(ctx, http.MethodPost, path, body, nil); err != nil {
		return fmt.Errorf("grant: %w", err)
	}
	return nil
}
