package tools

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"gratia/internal/sandbox/operator"
	"gratia/internal/ssrf"
)

// Platform-key policy (MEM-0, docs/PLAN_AI_MEMORY.md §7.1).
//
// HeaderMCPKey carries the platform-wide secret (GRATIA_MCP_PUBLISH_KEY) that
// GratiaMesh sandbox runners validate on POST /mcp. It must never reach an MCP
// server the platform does not operate (third-party servers, remote-URL
// sandboxes from bare-metal F2, other services sharing the namespace), or that
// server could replay it against every platform runner and the snapshot endpoint.
//
// Decision order:
//  1. Explicit `auth_type` in the mcp_servers config wins:
//     "gratia_key" → send; "none" / "bearer" (or any other value) → withhold.
//  2. Otherwise the key is sent only to platform-operated runners:
//     - in-cluster runners deployed by the sandbox operator, matched on the exact
//     shape produced by operator.InternalMCPURL (K8s) or operator.DockerMCPURL
//     (Compose): scheme http, port 8080, host `<name>.<ns>.svc` / `.svc.cluster.local`
//     or `gratiamesh-mcp-<sandbox>` when GRATIA_SANDBOX_OPERATOR=docker;
//     GRATIA_K8S_NAMESPACE (default "gratiamesh"). Other Services in the same
//     namespace on other ports (e.g. ai-memory on 49374) do not match;
//     - hosts listed in GRATIA_MCP_PLATFORM_KEY_HOSTS (comma-separated: exact
//     host, host:port, [ipv6] or a suffix starting with "."), for bare/custom
//     runners.
//  3. Everything else is withheld (fail closed).
//
// The HTTP client never follows redirects (see newMCPHTTPClient): net/http
// forwards custom headers such as HeaderMCPKey to the redirect target, even on
// a different host, so a 3xx from an allowed host could otherwise relay the key.

const (
	mcpAuthTypeGratiaKey = "gratia_key"

	envPlatformKeyHosts       = "GRATIA_MCP_PLATFORM_KEY_HOSTS"
	envAllowedPrivateMCPHosts = "GRATIA_MCP_ALLOWED_PRIVATE_HOSTS"
	envK8sNamespace           = "GRATIA_K8S_NAMESPACE"
	envSandboxOperator        = "GRATIA_SANDBOX_OPERATOR"
	defaultK8sNamespace       = "gratiamesh"

	// operatorRunnerPort is the port in operator.InternalMCPURL.
	operatorRunnerPort = "8080"

	// maxWithheldLogEntries bounds the de-dup set of withheld-key log lines.
	maxWithheldLogEntries = 1024
)

// newMCPHTTPClient returns a policy transport that blocks private targets
// unless they are operator-allowlisted, pins DNS results, and does not follow
// redirects. Callers bound requests with their own context deadlines.
func newMCPHTTPClient() *http.Client {
	return &http.Client{
		Transport: &mcpPolicyRoundTripper{transports: make(map[string]http.RoundTripper)},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func newMCPHTTPClientForURL(raw string, timeout time.Duration) *http.Client {
	client := ssrf.SafeHTTPClientWithAllowedPrivateHosts(timeout, mcpAllowedPrivateEndpoints(raw))
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return client
}

func mcpAllowedPrivateEndpoints(raw string) []string {
	seen := make(map[string]struct{})
	var endpoints []string
	add := func(endpoint string) {
		endpoint = strings.TrimSpace(endpoint)
		if endpoint == "" {
			return
		}
		if _, ok := seen[endpoint]; ok {
			return
		}
		seen[endpoint] = struct{}{}
		endpoints = append(endpoints, endpoint)
	}
	for _, endpoint := range strings.Split(os.Getenv(envAllowedPrivateMCPHosts), ",") {
		host, port, err := net.SplitHostPort(strings.TrimSpace(endpoint))
		if err == nil && port != "" {
			add(net.JoinHostPort(host, port))
		}
	}
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil && u.Port() == operatorRunnerPort && isOperatorRunner(u, normalizeHost(u.Hostname())) {
		add(u.Host)
	}
	return endpoints
}

type mcpPolicyRoundTripper struct {
	mu         sync.Mutex
	transports map[string]http.RoundTripper
}

func (t *mcpPolicyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	endpoints := mcpAllowedPrivateEndpoints(req.URL.String())
	key := strings.Join(endpoints, "|")
	t.mu.Lock()
	transport := t.transports[key]
	if transport == nil {
		transport = ssrf.SafeHTTPClientWithAllowedPrivateHosts(30*time.Second, endpoints).Transport
		t.transports[key] = transport
	}
	t.mu.Unlock()
	return transport.RoundTrip(req)
}

// mcpAuthTypeFromConfig returns the normalised `auth_type` of an mcp_servers
// config blob, or "" when unset or unparsable.
func mcpAuthTypeFromConfig(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var cfg struct {
		AuthType string `json:"auth_type"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(cfg.AuthType))
}

// shouldSendPlatformKey reports whether HeaderMCPKey may be attached to a
// request for serverURL. serverConfig is the mcp_servers.config JSON (nil for
// direct-URL invocations such as sandbox command tests).
func shouldSendPlatformKey(serverURL string, serverConfig []byte) bool {
	switch mcpAuthTypeFromConfig(serverConfig) {
	case "":
		// fall through to the host rule
	case mcpAuthTypeGratiaKey:
		return true
	default:
		return false
	}
	return isPlatformMCPHost(serverURL)
}

// isPlatformMCPHost reports whether serverURL points at a runner operated by
// this GratiaMesh installation.
func isPlatformMCPHost(serverURL string) bool {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil || u.User != nil {
		return false
	}
	host := normalizeHost(u.Hostname())
	if host == "" {
		return false
	}
	return isOperatorRunner(u, host) || isListedPlatformHost(host)
}

func isOperatorRunner(u *url.URL, host string) bool {
	if !strings.EqualFold(u.Scheme, "http") || u.Port() != operatorRunnerPort {
		return false
	}
	if isDockerSandboxOperator() && operator.IsDockerManagedRunnerHost(host) {
		return true
	}
	ns := strings.ToLower(strings.TrimSpace(os.Getenv(envK8sNamespace)))
	if ns == "" {
		ns = defaultK8sNamespace
	}
	for _, suffix := range []string{"." + ns + ".svc", "." + ns + ".svc.cluster.local"} {
		if hasLabelSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func isDockerSandboxOperator() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envSandboxOperator))) {
	case "docker":
		return true
	default:
		return false
	}
}

func isListedPlatformHost(host string) bool {
	for _, entry := range strings.Split(os.Getenv(envPlatformKeyHosts), ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.HasPrefix(entry, ".") {
			if hasLabelSuffix(host, normalizeHost(entry)) {
				return true
			}
			continue
		}
		// "host:port" / "[v6]:port": the port is not part of the decision.
		if h, _, splitErr := net.SplitHostPort(entry); splitErr == nil {
			entry = h
		}
		if host == normalizeHost(entry) {
			return true
		}
	}
	return false
}

// normalizeHost lowercases, strips IPv6 brackets and one trailing dot.
func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
	return strings.TrimSuffix(h, ".")
}

// hasLabelSuffix reports whether host ends with suffix (which starts with ".")
// and has at least one label before it.
func hasLabelSuffix(host, suffix string) bool {
	if !strings.HasPrefix(suffix, ".") {
		suffix = "." + suffix
	}
	return strings.HasSuffix(host, suffix) && len(host) > len(suffix)
}

// mcpLogTarget reduces a URL to scheme://host for logs: never userinfo, path
// or query (they may carry credentials).
func mcpLogTarget(serverURL string) string {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil || u.Host == "" {
		return "-"
	}
	return u.Scheme + "://" + u.Hostname()
}

var (
	platformKeyWithheldMu     sync.Mutex
	platformKeyWithheldLogged = map[string]struct{}{}
)

// logPlatformKeyWithheld emits one diagnostic line per (server, host) so
// operators can spot a platform runner that now needs `auth_type: gratia_key`
// (or an entry in GRATIA_MCP_PLATFORM_KEY_HOSTS) after MEM-0. Servers with an
// explicit auth_type are a deliberate choice and are not logged.
func logPlatformKeyWithheld(serverName, serverURL string, serverConfig []byte) {
	if mcpAuthTypeFromConfig(serverConfig) != "" {
		return
	}
	target := mcpLogTarget(serverURL)
	key := serverName + "|" + target
	platformKeyWithheldMu.Lock()
	if _, seen := platformKeyWithheldLogged[key]; seen || len(platformKeyWithheldLogged) >= maxWithheldLogEntries {
		platformKeyWithheldMu.Unlock()
		return
	}
	platformKeyWithheldLogged[key] = struct{}{}
	platformKeyWithheldMu.Unlock()

	log.Printf("[tools/mcp] event=platform_key_withheld mcp_server=%q target=%q hint=%q",
		serverName, target, "X-Gratia-MCP-Key not sent to a non-platform host; if this is a GratiaMesh runner set config.auth_type=gratia_key or "+envPlatformKeyHosts)
}
