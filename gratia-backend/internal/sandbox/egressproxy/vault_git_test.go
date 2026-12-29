package egressproxy

import (
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type staticResolver struct{ ip string }

func (r staticResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	return []net.IPAddr{{IP: net.ParseIP(r.ip)}}, nil
}

func TestVaultGitProxy_InjectsAuthAndEnforcesPolicy(t *testing.T) {
	var gotAuth, gotPath, gotQuery string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		if r.URL.Path == "/Guestbyte/redir.git/info/refs" {
			http.Redirect(w, r, "https://evil.example.com/steal", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "001e# service=git-upload-pack\n")
	}))
	defer upstream.Close()

	srv, err := NewServer([]string{"github.com"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.Resolver = staticResolver{ip: "140.82.121.4"}
	srv.VaultGitUpstreamScheme = "http"
	srv.VaultGitTransport = &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(upstream.URL, "http://"))
		},
	}

	const secretVal = "ghp_super_secret_vault_token_12345"
	if err := srv.SetVaultSession(VaultSession{
		SessionID: "abc123",
		Token:     "ephemeral-tok",
		Rules: []VaultGitRule{{
			Host:            "github.com",
			Username:        "x-access-token",
			Secret:          secretVal,
			AllowedPrefixes: []string{"Guestbyte/"},
			AllowPush:       false,
		}},
		ExpiresAt: time.Now().UTC().Add(time.Minute),
	}); err != nil {
		t.Fatalf("SetVaultSession: %v", err)
	}

	proxySrv := httptest.NewServer(srv)
	defer proxySrv.Close()

	doReq := func(method, path, user, pass string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, proxySrv.URL+path, nil)
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		if user != "" {
			req.SetBasicAuth(user, pass)
		}
		cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := cli.Do(req)
		if err != nil {
			t.Fatalf("Do: %v", err)
		}
		return resp
	}

	// 1. Valid git-upload-pack request injects Basic auth from Vault.
	resp := doReq(http.MethodGet, "/vault-git/github.com/Guestbyte/private.git/info/refs?service=git-upload-pack", "sess-abc123", "ephemeral-tok")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid clone status=%d body=%s", resp.StatusCode, string(body))
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+secretVal))
	if gotAuth != wantAuth {
		t.Fatalf("upstream auth mismatch")
	}
	if gotPath != "/Guestbyte/private.git/info/refs" || gotQuery != "service=git-upload-pack" {
		t.Fatalf("upstream path/query=%s?%s", gotPath, gotQuery)
	}
	if strings.Contains(string(body), secretVal) {
		t.Fatalf("secret leaked in response body")
	}

	// 2. Wrong session token rejected.
	resp = doReq(http.MethodGet, "/vault-git/github.com/Guestbyte/private.git/info/refs?service=git-upload-pack", "sess-abc123", "wrong")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong token status=%d, want 403", resp.StatusCode)
	}

	// 3. Push rejected when AllowPush=false.
	resp = doReq(http.MethodPost, "/vault-git/github.com/Guestbyte/private.git/git-receive-pack", "sess-abc123", "ephemeral-tok")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("push disabled status=%d, want 403", resp.StatusCode)
	}

	// 4. Non-Git API endpoint rejected.
	resp = doReq(http.MethodGet, "/vault-git/github.com/Guestbyte/user/repos", "sess-abc123", "ephemeral-tok")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-git endpoint status=%d, want 403", resp.StatusCode)
	}

	// 5. Repo outside allowed prefix rejected.
	resp = doReq(http.MethodGet, "/vault-git/github.com/otherorg/repo.git/info/refs?service=git-upload-pack", "sess-abc123", "ephemeral-tok")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("disallowed prefix status=%d, want 403", resp.StatusCode)
	}

	// 6. Cross-host redirect is NOT followed (prevents credential exfiltration).
	resp = doReq(http.MethodGet, "/vault-git/github.com/Guestbyte/redir.git/info/refs?service=git-upload-pack", "sess-abc123", "ephemeral-tok")
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("cross-host redirect status=%d, want 302 not followed", resp.StatusCode)
	}

	// 7. Control API PUT + DELETE roundtrip via Client.
	ctrlSrv := httptest.NewServer(srv.ControlHandler("op-tok"))
	defer ctrlSrv.Close()
	cli := &Client{BaseURL: ctrlSrv.URL, Token: "op-tok", HTTP: ctrlSrv.Client()}
	if err := cli.DeleteVaultSession(context.Background(), "abc123"); err != nil {
		t.Fatalf("DeleteVaultSession: %v", err)
	}
	resp = doReq(http.MethodGet, "/vault-git/github.com/Guestbyte/private.git/info/refs?service=git-upload-pack", "sess-abc123", "ephemeral-tok")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("revoked session status=%d, want 403", resp.StatusCode)
	}
}
