package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/ssrf"
	"gratia/internal/vaultsvc"
)

const (
	callHTTPMaxReqBody  = 1 << 20
	callHTTPMaxRespBody = 4 << 20
	callHTTPTimeout     = 30 * time.Second
)

type callHTTPInput struct {
	Binding string            `json:"binding"`
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    json.RawMessage   `json:"body,omitempty"`
}

func invokeCallHTTP(ctx context.Context, q *db.Queries, sandbox db.GratiaSandbox, input json.RawMessage) (json.RawMessage, error) {
	var in callHTTPInput
	if len(input) > 0 {
		if err := json.Unmarshal(input, &in); err != nil {
			return nil, fmt.Errorf("invalid call_http input: %w", err)
		}
	}
	alias := strings.TrimSpace(in.Binding)
	if alias == "" {
		metrics.IncVaultCallHTTP("sandbox", "bad_request")
		return nil, fmt.Errorf("binding alias is required")
	}
	method := strings.ToUpper(strings.TrimSpace(in.Method))
	if method == "" {
		method = http.MethodGet
	}
	binding, err := q.GetVaultSecretBindingByConsumerAlias(ctx, db.GetVaultSecretBindingByConsumerAliasParams{
		ConsumerKind: vaultsvc.ConsumerSandbox,
		ConsumerID:   sandbox.ID,
		Alias:        alias,
	})
	if err != nil {
		metrics.IncVaultCallHTTP("sandbox", "forbidden")
		return nil, fmt.Errorf("binding not found")
	}
	if binding.Purpose != vaultsvc.PurposeHTTPOutbound {
		metrics.IncVaultCallHTTP("sandbox", "forbidden")
		return nil, fmt.Errorf("binding purpose must be http_outbound")
	}
	var dest vaultsvc.DestinationPolicy
	_ = json.Unmarshal(binding.Destination, &dest)
	if err := vaultsvc.MatchDestination(dest, method, in.URL); err != nil {
		metrics.IncVaultCallHTTP("sandbox", "forbidden")
		return nil, err
	}
	if err := ssrf.AssertSafeHTTPURL(in.URL); err != nil {
		metrics.IncVaultCallHTTP("sandbox", "forbidden")
		return nil, fmt.Errorf("destination blocked: %w", err)
	}

	svc := vaultsvc.New(db.Pool)
	plain, sec, err := svc.ResolveActive(ctx, binding.SecretID)
	if err != nil {
		metrics.IncVaultCallHTTP("sandbox", "error")
		return nil, fmt.Errorf("credential unavailable")
	}
	defer func() {
		for i := range plain {
			plain[i] = 0
		}
	}()

	var bodyReader io.Reader
	if len(in.Body) > 0 && string(in.Body) != "null" {
		if len(in.Body) > callHTTPMaxReqBody {
			return nil, fmt.Errorf("request body too large")
		}
		bodyReader = bytes.NewReader(in.Body)
	}
	req, err := http.NewRequestWithContext(ctx, method, in.URL, bodyReader)
	if err != nil {
		return nil, err
	}
	for k, v := range in.Headers {
		lk := strings.ToLower(strings.TrimSpace(k))
		switch lk {
		case "authorization", "host", "cookie", "connection", "proxy-authorization",
			"proxy-authenticate", "transfer-encoding", "te", "trailer", "upgrade",
			"content-length", "keep-alive":
			continue
		default:
			if strings.HasPrefix(lk, "proxy-") {
				continue
			}
			req.Header.Set(k, v)
		}
	}
	injectAuth(req, sec, plain)

	client := ssrf.SafeHTTPClient(callHTTPTimeout)
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return fmt.Errorf("redirects disabled")
	}
	resp, err := client.Do(req)
	if err != nil {
		metrics.IncVaultCallHTTP("sandbox", "error")
		return nil, fmt.Errorf("upstream request failed")
	}
	defer resp.Body.Close()
	limited := io.LimitReader(resp.Body, callHTTPMaxRespBody+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		metrics.IncVaultCallHTTP("sandbox", "error")
		return nil, fmt.Errorf("read response failed")
	}
	if len(raw) > callHTTPMaxRespBody {
		metrics.IncVaultCallHTTP("sandbox", "error")
		return nil, fmt.Errorf("response too large")
	}
	raw = redactExact(raw, plain)
	outHeaders := map[string]string{}
	for k, vals := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "set-cookie" || lk == "www-authenticate" || strings.HasPrefix(lk, "proxy-") {
			continue
		}
		if len(vals) > 0 {
			outHeaders[k] = vals[0]
		}
	}
	metrics.IncVaultCallHTTP("sandbox", "ok")
	return json.Marshal(map[string]any{
		"status":  resp.StatusCode,
		"headers": outHeaders,
		"body":    string(raw),
	})
}

func injectAuth(req *http.Request, sec db.GratiaVaultSecret, plain []byte) {
	switch sec.CredentialType {
	case vaultsvc.TypeBearer:
		req.Header.Set("Authorization", "Bearer "+string(plain))
	case vaultsvc.TypeAPIKeyHeader:
		name := "X-API-Key"
		var cfg map[string]any
		_ = json.Unmarshal(sec.AuthConfig, &cfg)
		if h, ok := cfg["header_name"].(string); ok && strings.TrimSpace(h) != "" {
			name = strings.TrimSpace(h)
		}
		req.Header.Set(name, string(plain))
	case vaultsvc.TypeBasicPassword:
		user := ""
		var cfg map[string]any
		_ = json.Unmarshal(sec.AuthConfig, &cfg)
		if u, ok := cfg["username"].(string); ok {
			user = u
		}
		req.SetBasicAuth(user, string(plain))
	default:
		req.Header.Set("Authorization", "Bearer "+string(plain))
	}
}

func redactExact(body, secret []byte) []byte {
	if len(secret) == 0 || len(body) == 0 {
		return body
	}
	return bytes.ReplaceAll(body, secret, []byte("[redacted]"))
}
