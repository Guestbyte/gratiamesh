package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gratiamesh/cli/internal/client"
)

func TestJSONAndAuthHeader(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "path": r.URL.Path})
	}))
	defer srv.Close()

	c := client.NewClient(srv.URL, "sl_test", false)
	var out map[string]any
	if err := c.GetJSON(context.Background(), "/api/v1/agents", &out); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer sl_test" {
		t.Fatalf("auth=%q", gotAuth)
	}
	if out["ok"] != true {
		t.Fatalf("body=%v", out)
	}
}

func TestJSONError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"nope"}`, http.StatusBadRequest)
	}))
	defer srv.Close()
	c := client.NewClient(srv.URL, "", false)
	err := c.GetJSON(context.Background(), "/x", &map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("want HTTP 400 error, got %v", err)
	}
}

func TestUploadFile(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(fp, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	var gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			http.Error(w, err.Error(), 400)
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "queued",
			"bytes":  len(b),
			"name":   r.FormValue("name"),
		})
	}))
	defer srv.Close()

	c := client.NewClient(srv.URL, "tok", false)
	raw, code, err := c.UploadFile(context.Background(), "/api/v1/knowledge/upload", "file", fp, map[string]string{"name": "n1"})
	if err != nil {
		t.Fatal(err)
	}
	if code != 200 {
		t.Fatalf("code=%d", code)
	}
	if !strings.Contains(gotCT, "multipart/") {
		t.Fatalf("content-type=%q", gotCT)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out["name"] != "n1" || out["bytes"].(float64) != 5 {
		t.Fatalf("out=%v", out)
	}
}

func TestPollUntil(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		st := "running"
		if n >= 2 {
			st = "completed"
		}
		_ = json.NewEncoder(w).Encode([]map[string]string{{"status": st}})
	}))
	defer srv.Close()
	c := client.NewClient(srv.URL, "", false)
	err := c.PollUntil(context.Background(), "/runs", 10*time.Millisecond, time.Second, func(body []byte) bool {
		return strings.Contains(string(body), "completed")
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 2 {
		t.Fatalf("n=%d", n)
	}
}

func TestLogin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Gratia-Token-In-Body") != "1" {
			t.Error("missing token-in-body header")
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token":  "jwt-xyz",
			"refresh_token": "ref-xyz",
		})
	}))
	defer srv.Close()
	c := client.NewClient(srv.URL, "", false)
	res, err := c.Login(context.Background(), "a@b.c", "pw")
	if err != nil || res.AccessToken != "jwt-xyz" || res.RefreshToken != "ref-xyz" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestRefresh(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/refresh" {
			t.Fatalf("path=%s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token":  "new-access",
			"refresh_token": "new-refresh",
		})
	}))
	defer srv.Close()
	c := client.NewClient(srv.URL, "", false)
	res, err := c.Refresh(context.Background(), "old-ref")
	if err != nil || res.AccessToken != "new-access" {
		t.Fatalf("%+v %v", res, err)
	}
}
