//go:build integration

package datasources

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeGit_invalidConfig(t *testing.T) {
	r := probeGit([]byte(`{}`))
	if r.OK {
		t.Fatal("expected failure")
	}
}

func TestProbeGit_invalidJSON(t *testing.T) {
	r := probeGit([]byte(`not-json`))
	if r.OK {
		t.Fatal("expected failure")
	}
}

func TestProbeGit_missingCredentials(t *testing.T) {
	r := probeGit([]byte(`{"repo_url":"github.com/org/repo"}`))
	if r.OK {
		t.Fatal("expected failure")
	}
}

func TestProbeGit_success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "gituser" || pass != "secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	host := srv.URL[len("http://"):]
	cfg := `{"repo_url":"` + host + `/org/repo","user_name":"gituser","user_pat":"secret"}`
	r := probeGit([]byte(cfg))
	if !r.OK {
		t.Fatalf("expected ok, got %q", r.Message)
	}
}

func TestProbeGit_httpError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	}))
	defer srv.Close()

	host := srv.URL[len("http://"):]
	cfg := `{"repo_url":"` + host + `/org/repo.git","user_name":"u","user_pat":"p"}`
	r := probeGit([]byte(cfg))
	if r.OK {
		t.Fatal("expected failure")
	}
}
