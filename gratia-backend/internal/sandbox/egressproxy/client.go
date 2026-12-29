package egressproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Client talks to the egress-proxy control API from gratia-backend.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// DefaultClientFromEnv builds a Client when GRATIA_EGRESS_PROXY_CONTROL_URL is configured.
func DefaultClientFromEnv() *Client {
	u := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_EGRESS_PROXY_CONTROL_URL")), "/")
	if u == "" {
		return nil
	}
	return &Client{
		BaseURL: u,
		Token:   strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_TOKEN")),
		HTTP:    &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *Client) SyncAllowlist(ctx context.Context, domains []string) error {
	if c == nil || c.BaseURL == "" {
		return nil
	}
	body, err := json.Marshal(map[string]any{"domains": domains})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.BaseURL+"/v1/allowlist", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("X-Gratia-Operator-Token", c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("egress-proxy allowlist sync failed: HTTP %d", resp.StatusCode)
	}
	return nil
}

func (c *Client) DrainEvents(ctx context.Context) ([]Event, error) {
	if c == nil || c.BaseURL == "" {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/v1/events", nil)
	if err != nil {
		return nil, err
	}
	if c.Token != "" {
		req.Header.Set("X-Gratia-Operator-Token", c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("egress-proxy drain events failed: HTTP %d", resp.StatusCode)
	}
	var out struct {
		Events []Event `json:"events"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Events, nil
}

// SetVaultSession pushes ephemeral Vault Git credential rules for one sandbox session.
func (c *Client) SetVaultSession(ctx context.Context, sess VaultSession) error {
	if c == nil || c.BaseURL == "" {
		return fmt.Errorf("egress-proxy control URL is not configured")
	}
	body, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.BaseURL+"/v1/vault-sessions/"+url.PathEscape(sess.SessionID), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("X-Gratia-Operator-Token", c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("egress-proxy set vault session failed: HTTP %d", resp.StatusCode)
	}
	return nil
}

// DeleteVaultSession revokes ephemeral Vault Git credential rules when a sandbox session closes.
func (c *Client) DeleteVaultSession(ctx context.Context, sessionID string) error {
	if c == nil || c.BaseURL == "" || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.BaseURL+"/v1/vault-sessions/"+url.PathEscape(strings.TrimSpace(sessionID)), nil)
	if err != nil {
		return err
	}
	if c.Token != "" {
		req.Header.Set("X-Gratia-Operator-Token", c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("egress-proxy delete vault session failed: HTTP %d", resp.StatusCode)
	}
	return nil
}
