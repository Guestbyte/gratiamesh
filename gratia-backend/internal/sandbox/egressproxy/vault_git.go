package egressproxy

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const vaultGitPrefix = "/vault-git/"

// VaultGitRule binds one Git HTTPS host to a resolved Vault credential held only in egress-proxy memory.
type VaultGitRule struct {
	Host            string   `json:"host"`
	Username        string   `json:"username,omitempty"`
	Secret          string   `json:"secret"`
	AllowedPrefixes []string `json:"allowed_prefixes,omitempty"`
	AllowPush       bool     `json:"allow_push,omitempty"`
}

// VaultSession holds ephemeral Git credential rules for one active sandbox session.
type VaultSession struct {
	SessionID string         `json:"session_id"`
	Token     string         `json:"token"`
	Rules     []VaultGitRule `json:"rules"`
	ExpiresAt time.Time      `json:"expires_at"`
}

// SetVaultSession registers or replaces ephemeral Vault Git rules for a sandbox session.
func (s *Server) SetVaultSession(sess VaultSession) error {
	sid := strings.TrimSpace(sess.SessionID)
	if sid == "" {
		return fmt.Errorf("session_id is required")
	}
	if strings.TrimSpace(sess.Token) == "" {
		return fmt.Errorf("session token is required")
	}
	if sess.ExpiresAt.IsZero() {
		sess.ExpiresAt = time.Now().UTC().Add(time.Hour)
	}
	normRules := make([]VaultGitRule, 0, len(sess.Rules))
	for _, r := range sess.Rules {
		host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.Host), "."))
		if host == "" || net.ParseIP(host) != nil || strings.ContainsAny(host, "/:@ \t\r\n") {
			return fmt.Errorf("invalid vault git host %q", r.Host)
		}
		if r.Secret == "" {
			return fmt.Errorf("empty secret for host %q", host)
		}
		user := strings.TrimSpace(r.Username)
		if user == "" {
			user = "x-access-token"
		}
		prefixes := make([]string, 0, len(r.AllowedPrefixes))
		for _, p := range r.AllowedPrefixes {
			p = strings.TrimLeft(strings.TrimSpace(p), "/")
			if p != "" {
				prefixes = append(prefixes, p)
			}
		}
		normRules = append(normRules, VaultGitRule{
			Host:            host,
			Username:        user,
			Secret:          r.Secret,
			AllowedPrefixes: prefixes,
			AllowPush:       r.AllowPush,
		})
	}
	sess.SessionID = sid
	sess.Rules = normRules

	now := time.Now().UTC()
	s.mu.Lock()
	if s.vaultSessions == nil {
		s.vaultSessions = make(map[string]VaultSession)
	}
	for k, v := range s.vaultSessions {
		if !v.ExpiresAt.IsZero() && now.After(v.ExpiresAt) {
			delete(s.vaultSessions, k)
		}
	}
	s.vaultSessions[sid] = sess
	s.mu.Unlock()
	return nil
}

// DeleteVaultSession immediately revokes a sandbox session's Vault Git rules.
func (s *Server) DeleteVaultSession(sessionID string) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return
	}
	s.mu.Lock()
	delete(s.vaultSessions, sid)
	s.mu.Unlock()
}

func (s *Server) matchVaultRule(user, token, host string) (VaultGitRule, string, string, bool) {
	if !strings.HasPrefix(user, "sess-") || token == "" {
		return VaultGitRule{}, "", "vault_auth_required", false
	}
	sid := strings.TrimPrefix(user, "sess-")
	now := time.Now().UTC()

	s.mu.RLock()
	sess, ok := s.vaultSessions[sid]
	s.mu.RUnlock()
	if !ok {
		return VaultGitRule{}, sid, "vault_session_not_found", false
	}
	if !sess.ExpiresAt.IsZero() && now.After(sess.ExpiresAt) {
		s.DeleteVaultSession(sid)
		return VaultGitRule{}, sid, "vault_session_expired", false
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(sess.Token)) != 1 {
		return VaultGitRule{}, sid, "vault_auth_invalid", false
	}
	for _, r := range sess.Rules {
		if r.Host == host {
			return r, sid, "", true
		}
	}
	return VaultGitRule{}, sid, "vault_host_not_bound", false
}

// isAllowedGitSmartHTTP restricts the Vault proxy strictly to Git Smart HTTP endpoints.
func isAllowedGitSmartHTTP(method, repoPath, rawQuery string, allowPush bool) (bool, string) {
	if strings.Contains(repoPath, "..") || strings.ContainsAny(repoPath, "\r\n\x00") {
		return false, "vault_git_invalid_path"
	}
	switch {
	case method == http.MethodGet && strings.HasSuffix(repoPath, "/info/refs"):
		if strings.Contains(rawQuery, "service=git-upload-pack") {
			return true, ""
		}
		if allowPush && strings.Contains(rawQuery, "service=git-receive-pack") {
			return true, ""
		}
		return false, "vault_git_service_not_allowed"
	case method == http.MethodPost && strings.HasSuffix(repoPath, "/git-upload-pack"):
		return true, ""
	case method == http.MethodPost && strings.HasSuffix(repoPath, "/git-receive-pack"):
		if allowPush {
			return true, ""
		}
		return false, "vault_git_push_disabled"
	default:
		return false, "vault_git_endpoint_not_allowed"
	}
}

func matchesRepoPrefix(repoPath string, prefixes []string) bool {
	if len(prefixes) == 0 {
		return true
	}
	norm := strings.TrimLeft(repoPath, "/")
	for _, p := range prefixes {
		if strings.HasPrefix(norm, p) {
			return true
		}
	}
	return false
}

func (s *Server) handleVaultGit(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, vaultGitPrefix)
	hostPart, repoPath, ok := strings.Cut(rest, "/")
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(hostPart), "."))
	if !ok || host == "" || repoPath == "" {
		writeDenied(w, "vault_git_invalid_url", "expected /vault-git/<host>/<repo-path>")
		return
	}

	user, pass, hasAuth := r.BasicAuth()
	if !hasAuth {
		s.record(Event{Host: host, Port: "443", Allowed: false, Reason: "vault_auth_required"})
		w.Header().Set("WWW-Authenticate", `Basic realm="gratia-vault-git"`)
		writeDenied(w, "vault_auth_required", "sandbox session authentication required")
		return
	}
	rule, sessID, denyReason, matched := s.matchVaultRule(user, pass, host)
	if !matched {
		s.record(Event{Host: host, Port: "443", Allowed: false, Reason: denyReason, SessionID: sessID})
		writeDenied(w, denyReason, "no active Vault git binding for this session and host")
		return
	}

	if okEndpoint, epReason := isAllowedGitSmartHTTP(r.Method, repoPath, r.URL.RawQuery, rule.AllowPush); !okEndpoint {
		s.record(Event{Host: host, Port: "443", Allowed: false, Reason: epReason, SessionID: sessID})
		writeDenied(w, epReason, "only Git Smart HTTP clone/fetch endpoints are allowed")
		return
	}
	if !matchesRepoPrefix(repoPath, rule.AllowedPrefixes) {
		s.record(Event{Host: host, Port: "443", Allowed: false, Reason: "vault_git_repo_not_allowed", SessionID: sessID})
		writeDenied(w, "vault_git_repo_not_allowed", "repository path is not in allowed prefixes")
		return
	}

	pinnedAddr, reason, err := s.resolveAndPin(r.Context(), host, "443")
	if err != nil {
		s.record(Event{Host: host, Port: "443", Allowed: false, Reason: reason, SessionID: sessID})
		writeDenied(w, reason, err.Error())
		return
	}

	scheme := "https"
	if s.VaultGitUpstreamScheme != "" {
		scheme = s.VaultGitUpstreamScheme
	}
	targetURL := scheme + "://" + host + "/" + repoPath
	if r.URL.RawQuery != "" {
		targetURL += "?" + r.URL.RawQuery
	}

	outReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, r.Body)
	if err != nil {
		http.Error(w, "failed to build upstream request", http.StatusBadRequest)
		return
	}
	copyHeaders(outReq.Header, r.Header)
	outReq.Header.Del("Authorization")
	outReq.Header.Del("Proxy-Authorization")
	outReq.Header.Del("Cookie")
	cred := base64.StdEncoding.EncodeToString([]byte(rule.Username + ":" + rule.Secret))
	outReq.Header.Set("Authorization", "Basic "+cred)
	outReq.Host = host

	timeout := s.DialTimeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, pinnedAddr)
		},
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: host,
		},
	}
	if s.VaultGitTransport != nil {
		tr = s.VaultGitTransport
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Never leak Vault credentials to a different host on HTTP redirect.
			if !strings.EqualFold(req.URL.Hostname(), host) {
				return http.ErrUseLastResponse
			}
			if len(via) >= 3 {
				return http.ErrUseLastResponse
			}
			req.Header.Set("Authorization", "Basic "+cred)
			return nil
		},
	}

	resp, err := client.Do(outReq)
	if err != nil {
		s.record(Event{Host: host, Port: "443", Allowed: false, Reason: "vault_git_upstream_failed", SessionID: sessID})
		msg := strings.ReplaceAll(err.Error(), rule.Secret, "[REDACTED]")
		http.Error(w, "upstream git request failed: "+msg, http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	s.record(Event{Host: host, Port: "443", Allowed: true, Reason: "vault_git_allowed", SessionID: sessID})
	copyHeaders(w.Header(), resp.Header)
	w.Header().Del("WWW-Authenticate")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (s *Server) registerVaultControlRoutes(mux *http.ServeMux, authCheck func(http.ResponseWriter, *http.Request) bool) {
	mux.HandleFunc("/v1/vault-sessions/", func(w http.ResponseWriter, r *http.Request) {
		if !authCheck(w, r) {
			return
		}
		sid := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/v1/vault-sessions/"))
		if sid == "" || strings.Contains(sid, "/") {
			http.Error(w, "session_id required", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodPut:
			var sess VaultSession
			if err := json.NewDecoder(r.Body).Decode(&sess); err != nil {
				http.Error(w, "invalid JSON", http.StatusBadRequest)
				return
			}
			sess.SessionID = sid
			if err := s.SetVaultSession(sess); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			s.DeleteVaultSession(sid)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
}

func copyHeaders(dst, src http.Header) {
	for k, vals := range src {
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}
