package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Client wraps the HTTP client for GratiaMesh API.
type Client struct {
	BaseURL  string
	Token    string // sl_* or JWT
	Insecure bool

	httpClient *http.Client
}

// NewClient creates a client with defaults.
func NewClient(baseURL, token string, insecure bool) *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if insecure {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // CLI --insecure for local mkcert
	}
	return &Client{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		Token:    token,
		Insecure: insecure,
		httpClient: &http.Client{Transport: tr, Timeout: 120 * time.Second},
	}
}

func (c *Client) authHeaders(r *http.Request) {
	if c.Token != "" {
		r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.Token))
	}
}

// Do performs a generic HTTP request.
func (c *Client) Do(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	u := c.BaseURL + path
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	c.authHeaders(req)
	if body != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.httpClient.Do(req)
}

// JSON performs a request and decodes JSON.
func (c *Client) JSON(ctx context.Context, method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	resp, err := c.Do(ctx, method, path, rdr)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// GetJSON is GET + JSON decode.
func (c *Client) GetJSON(ctx context.Context, path string, out any) error {
	return c.JSON(ctx, http.MethodGet, path, nil, out)
}

// UploadFile posts multipart/form-data with a file field and optional string fields.
func (c *Client) UploadFile(ctx context.Context, path, fieldName, filePath string, fields map[string]string) ([]byte, int, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return nil, 0, err
		}
	}
	part, err := w.CreateFormFile(fieldName, filepath.Base(filePath))
	if err != nil {
		return nil, 0, err
	}
	if _, err := io.Copy(part, f); err != nil {
		return nil, 0, err
	}
	if err := w.Close(); err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, &buf)
	if err != nil {
		return nil, 0, err
	}
	c.authHeaders(req)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return raw, resp.StatusCode, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, resp.StatusCode, nil
}

// PollUntil repeatedly GETs a resource until the condition is true or timeout.
func (c *Client) PollUntil(ctx context.Context, path string, interval, timeout time.Duration, cond func(body []byte) bool) error {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		resp, err := c.Do(ctx, http.MethodGet, path, nil)
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if cond(b) {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout waiting for %s", path)
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// LoginResult holds tokens returned by login/refresh.
type LoginResult struct {
	AccessToken  string
	RefreshToken string
}

// Login exchanges email/password for access + refresh tokens.
func (c *Client) Login(ctx context.Context, email, password string) (LoginResult, error) {
	payload := map[string]string{"email": email, "password": password}
	b, err := json.Marshal(payload)
	if err != nil {
		return LoginResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/auth/login", bytes.NewReader(b))
	if err != nil {
		return LoginResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Gratia-Token-In-Body", "1")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return LoginResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return LoginResult{}, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return LoginResult{}, err
	}
	tok, _ := out["access_token"].(string)
	if tok == "" {
		return LoginResult{}, fmt.Errorf("no access_token in response")
	}
	ref, _ := out["refresh_token"].(string)
	return LoginResult{AccessToken: tok, RefreshToken: ref}, nil
}

// Refresh exchanges a refresh token for a new access (+ refresh) pair.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (LoginResult, error) {
	payload := map[string]string{"refresh_token": refreshToken}
	var out map[string]any
	if err := c.JSON(ctx, http.MethodPost, "/api/v1/auth/refresh", payload, &out); err != nil {
		return LoginResult{}, err
	}
	tok, _ := out["access_token"].(string)
	if tok == "" {
		return LoginResult{}, fmt.Errorf("no access_token in refresh response")
	}
	ref, _ := out["refresh_token"].(string)
	return LoginResult{AccessToken: tok, RefreshToken: ref}, nil
}
