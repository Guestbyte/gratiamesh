package operator

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type remoteWorkspaceRuntime struct {
	baseURL string
	token   string
}

func newRemoteWorkspaceRuntimeFromEnv() (WorkspaceRuntime, error) {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_URL")), "/")
	if base == "" {
		return nil, fmt.Errorf("GRATIA_SANDBOX_OPERATOR_URL is required for docker workspace mode")
	}
	token := strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_TOKEN"))
	if token == "" {
		return nil, fmt.Errorf("GRATIA_SANDBOX_OPERATOR_TOKEN is required for docker workspace mode")
	}
	return &remoteWorkspaceRuntime{baseURL: base, token: token}, nil
}

// NewRemoteWorkspaceRuntime creates a remote client for tests or custom wiring.
func NewRemoteWorkspaceRuntime(baseURL, token string) WorkspaceRuntime {
	return &remoteWorkspaceRuntime{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:   strings.TrimSpace(token),
	}
}

func (r *remoteWorkspaceRuntime) Enabled() bool       { return true }
func (r *remoteWorkspaceRuntime) RuntimeName() string { return "docker" }

func (r *remoteWorkspaceRuntime) doJSON(ctx context.Context, method, path string, timeout time.Duration, body interface{}, out interface{}) error {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	cli := &http.Client{Timeout: timeout}
	resp, err := cli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("sandbox-operator %s %s: status %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (r *remoteWorkspaceRuntime) Create(ctx context.Context, in WorkspaceCreateInput) (string, error) {
	var out struct {
		RuntimeID string `json:"runtime_id"`
	}
	if err := r.doJSON(ctx, http.MethodPost, "/v1/workspaces/create", 180*time.Second, in, &out); err != nil {
		return "", err
	}
	return out.RuntimeID, nil
}

func (r *remoteWorkspaceRuntime) Exec(ctx context.Context, in WorkspaceExecInput) (WorkspaceExecResult, error) {
	tSec := in.TimeoutSeconds
	if tSec <= 0 {
		tSec = 120
	}
	if tSec > 600 {
		tSec = 600
	}
	// Per-command client timeout so commands up to 10m are not cut at 120s.
	var out WorkspaceExecResult
	if err := r.doJSON(ctx, http.MethodPost, "/v1/workspaces/exec", time.Duration(tSec+30)*time.Second, in, &out); err != nil {
		return WorkspaceExecResult{}, err
	}
	return out, nil
}

func (r *remoteWorkspaceRuntime) CancelExec(ctx context.Context, runtimeID, commandID string) error {
	return r.doJSON(ctx, http.MethodPost, "/v1/workspaces/cancel", 20*time.Second, map[string]string{
		"runtime_id": runtimeID,
		"command_id": commandID,
	}, nil)
}

func (r *remoteWorkspaceRuntime) PutFiles(ctx context.Context, in WorkspacePutFilesInput) error {
	return r.doJSON(ctx, http.MethodPost, "/v1/workspaces/put-files", 120*time.Second, in, nil)
}

func (r *remoteWorkspaceRuntime) GetFile(ctx context.Context, runtimeID, target, relPath string, maxBytes int64) ([]byte, error) {
	var out struct {
		ContentBase64 string `json:"content_base64"`
	}
	q := url.Values{}
	q.Set("runtime_id", runtimeID)
	q.Set("target", target)
	q.Set("path", relPath)
	if maxBytes > 0 {
		q.Set("max_bytes", strconv.FormatInt(maxBytes, 10))
	}
	if err := r.doJSON(ctx, http.MethodGet, "/v1/workspaces/get-file?"+q.Encode(), 120*time.Second, nil, &out); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(out.ContentBase64)
}

func (r *remoteWorkspaceRuntime) ListFiles(ctx context.Context, runtimeID, target, subPath string) ([]WorkspaceFileEntry, error) {
	var out struct {
		Files []WorkspaceFileEntry `json:"files"`
	}
	q := url.Values{}
	q.Set("runtime_id", runtimeID)
	q.Set("target", target)
	if subPath != "" {
		q.Set("path", subPath)
	}
	if err := r.doJSON(ctx, http.MethodGet, "/v1/workspaces/list-files?"+q.Encode(), 30*time.Second, nil, &out); err != nil {
		return nil, err
	}
	return out.Files, nil
}

func (r *remoteWorkspaceRuntime) Delete(ctx context.Context, runtimeID string, slot int) error {
	return r.doJSON(ctx, http.MethodPost, "/v1/workspaces/delete", 30*time.Second, map[string]interface{}{
		"runtime_id": runtimeID,
		"slot":       slot,
	}, nil)
}

func (r *remoteWorkspaceRuntime) List(ctx context.Context) ([]WorkspaceInfo, error) {
	var out struct {
		Workspaces []WorkspaceInfo `json:"workspaces"`
	}
	if err := r.doJSON(ctx, http.MethodGet, "/v1/workspaces/list", 30*time.Second, nil, &out); err != nil {
		return nil, err
	}
	return out.Workspaces, nil
}

func (r *remoteWorkspaceRuntime) ExportWorkspaceTar(ctx context.Context, runtimeID string, maxBytes int64) ([]byte, error) {
	q := url.Values{}
	q.Set("runtime_id", runtimeID)
	if maxBytes > 0 {
		q.Set("max_bytes", strconv.FormatInt(maxBytes, 10))
	}
	var out struct {
		ContentBase64 string `json:"content_base64"`
		TooLarge      bool   `json:"too_large,omitempty"`
	}
	if err := r.doJSON(ctx, http.MethodGet, "/v1/workspaces/export-tar?"+q.Encode(), 180*time.Second, nil, &out); err != nil {
		if strings.Contains(err.Error(), "snapshot exceeds") || strings.Contains(err.Error(), "413") {
			return nil, ErrSnapshotTooLarge
		}
		return nil, err
	}
	if out.TooLarge {
		return nil, ErrSnapshotTooLarge
	}
	return base64.StdEncoding.DecodeString(out.ContentBase64)
}

func (r *remoteWorkspaceRuntime) ImportWorkspaceTar(ctx context.Context, runtimeID string, tarGz []byte) error {
	return r.doJSON(ctx, http.MethodPost, "/v1/workspaces/import-tar", 180*time.Second, map[string]interface{}{
		"runtime_id":     runtimeID,
		"content_base64": base64.StdEncoding.EncodeToString(tarGz),
	}, nil)
}

func (r *remoteWorkspaceRuntime) Stats(ctx context.Context, runtimeID string) (WorkspaceStats, error) {
	q := url.Values{}
	q.Set("runtime_id", runtimeID)
	var out WorkspaceStats
	if err := r.doJSON(ctx, http.MethodGet, "/v1/workspaces/stats?"+q.Encode(), 15*time.Second, nil, &out); err != nil {
		return WorkspaceStats{}, err
	}
	return out, nil
}

func (r *remoteWorkspaceRuntime) RuntimeHealth(ctx context.Context) WorkspaceRuntimeHealth {
	var out WorkspaceRuntimeHealth
	if err := r.doJSON(ctx, http.MethodGet, "/v1/workspaces/health", 10*time.Second, nil, &out); err != nil {
		return WorkspaceRuntimeHealth{Error: err.Error()}
	}
	return out
}
