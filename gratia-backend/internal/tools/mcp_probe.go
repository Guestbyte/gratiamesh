package tools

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

// mcpProbeDefaultTimeout caps the admin sandbox probe handshake.
const mcpProbeDefaultTimeout = 5 * time.Second

// SanitizeMCPProbeURL removes URL components that commonly carry credentials.
// Invalid input is never returned verbatim.
func SanitizeMCPProbeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "[invalid URL]"
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/")
}

// ProbeMCPServer performs an unauthenticated JSON-RPC initialize handshake.
// It deliberately does not use the shared API↔MCP key: an admin-supplied URL
// is untrusted and must never receive a shared secret. Remote MCP endpoints
// that require authentication cannot be probed until a safe per-endpoint
// credential design exists. Redirects are not followed, to prevent credentials
// or requests being forwarded to an unexpected destination.
func ProbeMCPServer(ctx context.Context, serverURL string, timeout time.Duration) error {
	trimmed := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid mcp probe URL (http/https required)")
	}
	if timeout <= 0 {
		timeout = mcpProbeDefaultTimeout
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	payload, err := json.Marshal(mcpJSONRPCRequest{
		JSONRPC: "2.0",
		ID:      "probe",
		Method:  "initialize",
		Params: map[string]interface{}{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]interface{}{},
			"clientInfo": map[string]interface{}{
				"name":    "gratiamesh",
				"version": "dev",
			},
		},
	})
	if err != nil {
		return fmt.Errorf("could not build mcp initialize probe")
	}
	// URL userinfo is not an authentication mechanism for this unauthenticated
	// probe; remove it so net/http cannot synthesize a Basic Authorization header.
	u.User = nil
	requestURL := u.String()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodPost, requestURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("invalid mcp probe URL (http/https required)")
	}
	req.Header.Set("Content-Type", "application/json")

	transport := &http.Transport{Proxy: nil}
	if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = defaultTransport.Clone()
		transport.Proxy = nil // avoid ambient proxy credentials on untrusted destinations
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		// Do not wrap transport errors: they may include credential-bearing URLs.
		return fmt.Errorf("mcp probe request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("mcp probe HTTP status %d", resp.StatusCode)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("could not read mcp probe response")
	}
	var reply struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(respBody, &reply); err != nil {
		return fmt.Errorf("invalid mcp initialize response")
	}
	if reply.JSONRPC != "2.0" || string(reply.ID) != `"probe"` || len(reply.Result) == 0 || string(reply.Result) == "null" || len(reply.Error) != 0 && string(reply.Error) != "null" {
		return fmt.Errorf("invalid mcp initialize response")
	}
	var result struct {
		ProtocolVersion string                 `json:"protocolVersion"`
		Capabilities    map[string]interface{} `json:"capabilities"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(reply.Result, &result); err != nil ||
		result.ProtocolVersion == "" || result.Capabilities == nil ||
		result.ServerInfo.Name == "" || result.ServerInfo.Version == "" {
		return fmt.Errorf("invalid mcp initialize response")
	}
	return nil
}
