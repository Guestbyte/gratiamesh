package tools

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"gratia/internal/vaultresolve"

	"github.com/google/uuid"
)

const (
	mcpAcceptHeader    = "application/json, text/event-stream"
	headerMCPSessionID = "Mcp-Session-Id"
	mcpProtocolVersion = "2025-03-26"
	mcpAuthTypeBearer  = "bearer"
	mcpAuthTypeNone    = "none"
)

type mcpServerAuth struct {
	authType      string
	bearerSecret  string
	authSecretRef string // vault UUID; when set, sole source at request time
}

func parseMCPServerAuth(raw []byte) mcpServerAuth {
	out := mcpServerAuth{authType: mcpAuthTypeFromConfig(raw)}
	if len(raw) == 0 {
		return out
	}
	var cfg struct {
		AuthSecret    string `json:"auth_secret"`
		AuthSecretRef string `json:"auth_secret_ref"`
	}
	_ = json.Unmarshal(raw, &cfg)
	out.bearerSecret = strings.TrimSpace(cfg.AuthSecret)
	out.authSecretRef = strings.TrimSpace(cfg.AuthSecretRef)
	return out
}

func (a mcpServerAuth) resolveBearer(ctx context.Context) (string, error) {
	if a.authSecretRef != "" {
		uid, err := uuid.Parse(a.authSecretRef)
		if err != nil {
			return "", fmt.Errorf("auth_secret_ref: %w", err)
		}
		plain, _, err := vaultresolve.OpenRef(ctx, vaultresolve.Pool(), uuid.NullUUID{UUID: uid, Valid: true})
		return strings.TrimSpace(plain), err
	}
	return a.bearerSecret, nil
}

func mcpCredentialFingerprint(auth mcpServerAuth, sendPlatformKey bool) string {
	if sendPlatformKey {
		return "platform-key"
	}
	if auth.authType == mcpAuthTypeBearer {
		if auth.authSecretRef != "" {
			sum := sha256.Sum256([]byte("ref:" + auth.authSecretRef))
			return "bearer-ref:" + hex.EncodeToString(sum[:8])
		}
		if auth.bearerSecret != "" {
			sum := sha256.Sum256([]byte(auth.bearerSecret))
			return "bearer:" + hex.EncodeToString(sum[:8])
		}
	}
	return "none"
}

func mcpInitCacheKey(serverName, serverURL string, auth mcpServerAuth, sendPlatformKey bool) string {
	return serverName + "|" + serverURL + "|" + mcpCredentialFingerprint(auth, sendPlatformKey)
}

type mcpSessionEntry struct {
	sessionID string
}

func setMCPSession(cacheKey, sessionID string) {
	if strings.TrimSpace(sessionID) == "" {
		return
	}
	mcpSessionCache.Store(cacheKey, mcpSessionEntry{sessionID: sessionID})
}

func getMCPSession(cacheKey string) string {
	if v, ok := mcpSessionCache.Load(cacheKey); ok {
		if e, ok := v.(mcpSessionEntry); ok {
			return e.sessionID
		}
	}
	return ""
}

func clearMCPSession(cacheKey string) {
	mcpSessionCache.Delete(cacheKey)
}

func applyMCPAuthHeaders(req *http.Request, auth mcpServerAuth, sendPlatformKey bool) error {
	req.Header.Set("Accept", mcpAcceptHeader)
	if sendPlatformKey {
		key, err := resolveMCPInvokeKeyCtx(req.Context())
		if err != nil {
			return fmt.Errorf("mcp invoke auth: %w", err)
		}
		req.Header.Set(HeaderMCPKey, key)
		return nil
	}
	if auth.authType == mcpAuthTypeBearer {
		tok, err := auth.resolveBearer(req.Context())
		if err != nil {
			return fmt.Errorf("mcp bearer: %w", err)
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	return nil
}

func decodeMCPRPCPayload(body []byte, wantID string, out interface{}) error {
	var rpcResp mcpJSONRPCResponse
	if err := json.Unmarshal(body, &rpcResp); err != nil {
		return fmt.Errorf("decode mcp response: %w", err)
	}
	if rpcResp.Error != nil {
		return fmt.Errorf("mcp rpc error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	if out == nil || len(rpcResp.Result) == 0 {
		return nil
	}
	if err := json.Unmarshal(rpcResp.Result, out); err != nil {
		return fmt.Errorf("decode mcp result: %w", err)
	}
	_ = wantID
	return nil
}

func readMCPResponseBody(resp *http.Response, wantID string) ([]byte, error) {
	ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "text/event-stream") {
		return readMCPSSEBody(resp.Body, wantID)
	}
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, mcpMaxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read mcp response: %w", err)
	}
	if len(respBody) > mcpMaxResponseBytes {
		return nil, fmt.Errorf("mcp response too large")
	}
	return respBody, nil
}

func readMCPSSEBody(r io.Reader, wantID string) ([]byte, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), mcpMaxResponseBytes)
	var lastMatch []byte
	total := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		total += len(payload)
		if total > mcpMaxResponseBytes {
			return nil, fmt.Errorf("mcp response too large")
		}
		if sseMessageMatchesID([]byte(payload), wantID) {
			lastMatch = []byte(payload)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read mcp sse: %w", err)
	}
	if len(lastMatch) == 0 {
		return nil, fmt.Errorf("decode mcp response: no sse message for id %q", wantID)
	}
	return lastMatch, nil
}

func sseMessageMatchesID(payload []byte, wantID string) bool {
	wantID = strings.TrimSpace(wantID)
	if wantID == "" {
		return true
	}
	var envelope struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return false
	}
	if len(envelope.ID) == 0 {
		return false
	}
	var asString string
	if err := json.Unmarshal(envelope.ID, &asString); err == nil {
		return asString == wantID
	}
	var asNumber json.Number
	if err := json.Unmarshal(envelope.ID, &asNumber); err == nil {
		return asNumber.String() == wantID
	}
	return bytes.Equal(envelope.ID, []byte(`"`+wantID+`"`))
}

func postMCPMessage(
	ctx context.Context,
	client mcpHTTPDoer,
	serverURL string,
	payload mcpJSONRPCRequest,
	auth mcpServerAuth,
	sendPlatformKey bool,
	sessionID string,
) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal mcp request: %w", err)
	}
	req, err := httpNewMCPPost(ctx, serverURL, body)
	if err != nil {
		return nil, err
	}
	if err := applyMCPAuthHeaders(req, auth, sendPlatformKey); err != nil {
		return nil, err
	}
	if sessionID != "" {
		req.Header.Set(headerMCPSessionID, sessionID)
	}
	return client.Do(req)
}

func httpNewMCPPost(ctx context.Context, serverURL string, body []byte) (*http.Request, error) {
	u, err := parseMCPServerURL(serverURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(u.String(), "/"), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build mcp request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func parseMCPServerURL(serverURL string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid mcp server URL")
	}
	return u, nil
}
