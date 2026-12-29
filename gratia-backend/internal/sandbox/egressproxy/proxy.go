// Package egressproxy implements a minimal forward HTTP/CONNECT proxy for
// agent workspace sandboxes with domain allowlist filtering and SSRF protection.
package egressproxy

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"gratia/internal/ssrf"
)

const (
	DefaultProxyAddr   = ":3128"
	DefaultControlAddr = ":8091"
	maxEventBuffer     = 500
)

var defaultAllowlist = []string{
	"pypi.org",
	"files.pythonhosted.org",
	"github.com",
	"codeload.github.com",
	"objects.githubusercontent.com",
}

// DefaultAllowlist returns a fresh copy of the default allowed domains for pip and git.
func DefaultAllowlist() []string {
	out := make([]string, len(defaultAllowlist))
	copy(out, defaultAllowlist)
	return out
}

var domainLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// NormalizeAllowlist validates and normalizes domain patterns (exact host or *.subdomain wildcard).
func NormalizeAllowlist(raw []string) ([]string, error) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		d := strings.ToLower(strings.TrimSpace(entry))
		d = strings.TrimSuffix(d, ".")
		if d == "" {
			continue
		}
		if strings.ContainsAny(d, "/:@ \t\r\n") {
			return nil, fmt.Errorf("invalid allowlist domain %q: must be a hostname or *.domain pattern", entry)
		}
		wildcard := false
		host := d
		if strings.HasPrefix(d, "*.") {
			wildcard = true
			host = strings.TrimPrefix(d, "*.")
		} else if strings.Contains(d, "*") {
			return nil, fmt.Errorf("invalid allowlist domain %q: wildcard only allowed as leading '*.'", entry)
		}
		if strings.Contains(host, "*") {
			return nil, fmt.Errorf("invalid allowlist domain %q: multiple wildcards not allowed", entry)
		}
		if net.ParseIP(host) != nil {
			return nil, fmt.Errorf("invalid allowlist domain %q: IP literals are not allowed", entry)
		}
		labels := strings.Split(host, ".")
		if len(labels) < 2 {
			return nil, fmt.Errorf("invalid allowlist domain %q: must include at least two labels", entry)
		}
		for _, lbl := range labels {
			if !domainLabelRe.MatchString(lbl) {
				return nil, fmt.Errorf("invalid allowlist domain %q: invalid label %q", entry, lbl)
			}
		}
		norm := host
		if wildcard {
			norm = "*." + host
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
}

// MatchDomain reports whether host matches a normalized allowlist pattern.
func MatchDomain(host string, patterns []string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if h == "" || net.ParseIP(h) != nil {
		return false
	}
	for _, p := range patterns {
		if strings.HasPrefix(p, "*.") {
			suffix := strings.TrimPrefix(p, "*.")
			if strings.HasSuffix(h, "."+suffix) && len(h) > len(suffix)+1 {
				return true
			}
			continue
		}
		if h == p {
			return true
		}
	}
	return false
}

// Event records one egress decision without paths, queries, or bodies.
type Event struct {
	Host      string    `json:"host"`
	Port      string    `json:"port"`
	Allowed   bool      `json:"allowed"`
	Reason    string    `json:"reason"`
	SessionID string    `json:"session_id,omitempty"`
	At        time.Time `json:"at"`
}

// Resolver allows tests to inject deterministic DNS results (including rebinding scenarios).
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Server is an HTTP/CONNECT forward proxy enforcing a domain allowlist and SSRF IP blocking.
type Server struct {
	mu            sync.RWMutex
	allowlist     []string
	events        []Event
	vaultSessions map[string]VaultSession

	Resolver               Resolver
	DialTimeout            time.Duration
	OnEvent                func(Event)
	VaultGitTransport      *http.Transport // test hook
	VaultGitUpstreamScheme string          // test hook (defaults to "https")
}

// NewServer creates a Server with the given normalized allowlist (defaults to DefaultAllowlist if nil).
func NewServer(domains []string) (*Server, error) {
	if domains == nil {
		domains = DefaultAllowlist()
	}
	norm, err := NormalizeAllowlist(domains)
	if err != nil {
		return nil, err
	}
	return &Server{
		allowlist:   norm,
		Resolver:    net.DefaultResolver,
		DialTimeout: 15 * time.Second,
	}, nil
}

// SetAllowlist replaces the active domain allowlist atomically.
func (s *Server) SetAllowlist(domains []string) error {
	norm, err := NormalizeAllowlist(domains)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.allowlist = norm
	s.mu.Unlock()
	return nil
}

// Allowlist returns a copy of the active allowlist.
func (s *Server) Allowlist() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, len(s.allowlist))
	copy(out, s.allowlist)
	return out
}

// DrainEvents returns and clears buffered egress events.
func (s *Server) DrainEvents() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.events) == 0 {
		return nil
	}
	out := s.events
	s.events = nil
	return out
}

func (s *Server) record(ev Event) {
	ev.At = time.Now().UTC()
	s.mu.Lock()
	if len(s.events) >= maxEventBuffer {
		copy(s.events, s.events[1:])
		s.events[len(s.events)-1] = ev
	} else {
		s.events = append(s.events, ev)
	}
	s.mu.Unlock()
	if s.OnEvent != nil {
		s.OnEvent(ev)
	}
}

func extractSessionID(r *http.Request) string {
	hdr := strings.TrimSpace(r.Header.Get("Proxy-Authorization"))
	if !strings.HasPrefix(hdr, "Basic ") {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(hdr, "Basic ")))
	if err != nil {
		return ""
	}
	user, _, _ := strings.Cut(string(raw), ":")
	if strings.HasPrefix(user, "sess-") {
		return strings.TrimPrefix(user, "sess-")
	}
	return ""
}

func (s *Server) resolveAndPin(ctx context.Context, host, port string) (string, string, error) {
	if port != "443" && port != "80" {
		return "", "port_not_allowed", fmt.Errorf("port %s not allowed (only 80 and 443)", port)
	}
	if net.ParseIP(host) != nil {
		return "", "ip_literal_not_allowed", fmt.Errorf("IP literal destinations are not allowed")
	}
	if !MatchDomain(host, s.Allowlist()) {
		return "", "domain_not_allowed", fmt.Errorf("domain %q is not in egress allowlist", host)
	}
	res := s.Resolver
	if res == nil {
		res = net.DefaultResolver
	}
	ips, err := res.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return "", "dns_failed", fmt.Errorf("DNS lookup failed for %q", host)
	}
	var chosen net.IP
	for _, ipa := range ips {
		if ssrf.IsBlockedIP(ipa.IP) {
			return "", "blocked_ip", fmt.Errorf("host %q resolved to blocked IP", host)
		}
		if chosen == nil {
			chosen = ipa.IP
		}
	}
	return net.JoinHostPort(chosen.String(), port), "allowed", nil
}

func writeDenied(w http.ResponseWriter, reason, msg string) {
	w.Header().Set("X-Gratia-Egress-Denied", reason)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = io.WriteString(w, "egress denied ("+reason+"): "+msg+"\n")
}

// ServeHTTP handles both CONNECT tunnels (HTTPS) and plain HTTP forward proxy requests.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		s.handleConnect(w, r)
		return
	}
	if r.URL != nil && strings.HasPrefix(r.URL.Path, vaultGitPrefix) {
		s.handleVaultGit(w, r)
		return
	}
	s.handleHTTP(w, r)
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	sessID := extractSessionID(r)
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
		port = "443"
	}
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	pinnedAddr, reason, err := s.resolveAndPin(r.Context(), host, port)
	if err != nil {
		s.record(Event{Host: host, Port: port, Allowed: false, Reason: reason, SessionID: sessID})
		writeDenied(w, reason, err.Error())
		return
	}

	timeout := s.DialTimeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	upstream, err := dialer.DialContext(r.Context(), "tcp", pinnedAddr)
	if err != nil {
		s.record(Event{Host: host, Port: port, Allowed: false, Reason: "dial_failed", SessionID: sessID})
		http.Error(w, "upstream dial failed", http.StatusBadGateway)
		return
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = upstream.Close()
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	clientConn, clientBuf, err := hj.Hijack()
	if err != nil {
		_ = upstream.Close()
		return
	}
	s.record(Event{Host: host, Port: port, Allowed: true, Reason: "allowed", SessionID: sessID})

	if _, err := io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		_ = clientConn.Close()
		_ = upstream.Close()
		return
	}
	go func() {
		defer clientConn.Close()
		defer upstream.Close()
		done := make(chan struct{}, 2)
		go func() {
			_, _ = io.Copy(upstream, clientBuf)
			if tc, ok := upstream.(*net.TCPConn); ok {
				_ = tc.CloseWrite()
			}
			done <- struct{}{}
		}()
		go func() {
			_, _ = io.Copy(clientConn, upstream)
			if tc, ok := clientConn.(*net.TCPConn); ok {
				_ = tc.CloseWrite()
			}
			done <- struct{}{}
		}()
		<-done
		<-done
	}()
}

func (s *Server) handleHTTP(w http.ResponseWriter, r *http.Request) {
	sessID := extractSessionID(r)
	if r.URL == nil || (r.URL.Scheme != "http" && r.URL.Scheme != "https") {
		writeDenied(w, "invalid_request", "absolute http/https URL required")
		return
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.URL.Hostname()), "."))
	port := r.URL.Port()
	if port == "" {
		if r.URL.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	pinnedAddr, reason, err := s.resolveAndPin(r.Context(), host, port)
	if err != nil {
		s.record(Event{Host: host, Port: port, Allowed: false, Reason: reason, SessionID: sessID})
		writeDenied(w, reason, err.Error())
		return
	}

	timeout := s.DialTimeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
			return d.DialContext(ctx, "tcp", pinnedAddr)
		},
		DisableCompression: true,
	}
	defer tr.CloseIdleConnections()

	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	outReq.Header.Del("Proxy-Authorization")
	outReq.Header.Del("Proxy-Connection")

	resp, err := tr.RoundTrip(outReq)
	if err != nil {
		s.record(Event{Host: host, Port: port, Allowed: false, Reason: "dial_failed", SessionID: sessID})
		http.Error(w, "upstream request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	s.record(Event{Host: host, Port: port, Allowed: true, Reason: "allowed", SessionID: sessID})

	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// ControlHandler returns the authenticated admin control API for updating the allowlist and draining events.
func (s *Server) ControlHandler(token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok\n")
	})
	authCheck := func(w http.ResponseWriter, r *http.Request) bool {
		if token == "" {
			return true
		}
		got := strings.TrimSpace(r.Header.Get("X-Gratia-Operator-Token"))
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux.HandleFunc("/v1/allowlist", func(w http.ResponseWriter, r *http.Request) {
		if !authCheck(w, r) {
			return
		}
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"domains": s.Allowlist()})
		case http.MethodPut:
			var body struct {
				Domains []string `json:"domains"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "invalid JSON", http.StatusBadRequest)
				return
			}
			if err := s.SetAllowlist(body.Domains); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"domains": s.Allowlist()})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/v1/events", func(w http.ResponseWriter, r *http.Request) {
		if !authCheck(w, r) {
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"events": s.DrainEvents()})
	})
	s.registerVaultControlRoutes(mux, authCheck)
	return mux
}

// Run starts the standalone egress-proxy role (GRATIA_ROLE=egress-proxy).
func Run() {
	proxyAddr := strings.TrimSpace(os.Getenv("GRATIA_EGRESS_PROXY_ADDR"))
	if proxyAddr == "" {
		proxyAddr = DefaultProxyAddr
	}
	controlAddr := strings.TrimSpace(os.Getenv("GRATIA_EGRESS_CONTROL_ADDR"))
	if controlAddr == "" {
		controlAddr = DefaultControlAddr
	}
	token := strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_TOKEN"))

	var initial []string
	if envList := strings.TrimSpace(os.Getenv("GRATIA_EGRESS_ALLOWLIST")); envList != "" {
		for _, part := range strings.Split(envList, ",") {
			if p := strings.TrimSpace(part); p != "" {
				initial = append(initial, p)
			}
		}
	}
	srv, err := NewServer(initial)
	if err != nil {
		log.Fatalf("[egress-proxy] invalid initial allowlist: %v", err)
	}

	proxyHTTP := &http.Server{
		Addr:              proxyAddr,
		Handler:           srv,
		ReadHeaderTimeout: 15 * time.Second,
	}
	controlHTTP := &http.Server{
		Addr:              controlAddr,
		Handler:           srv.ControlHandler(token),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 2)
	go func() {
		log.Printf("[egress-proxy] listening proxy=%s domains=%d", proxyAddr, len(srv.Allowlist()))
		if err := proxyHTTP.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	go func() {
		log.Printf("[egress-proxy] listening control=%s", controlAddr)
		if err := controlHTTP.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-sigCh:
		log.Printf("[egress-proxy] shutting down on %s", sig)
	case err := <-errCh:
		log.Fatalf("[egress-proxy] fatal: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = proxyHTTP.Shutdown(ctx)
	_ = controlHTTP.Shutdown(ctx)
}
