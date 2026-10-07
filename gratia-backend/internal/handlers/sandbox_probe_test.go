package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"gratia/internal/db"
	"gratia/internal/tools"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type fakeSandboxProber struct {
	err error
	url string
}

func (f *fakeSandboxProber) ProbeMCP(_ context.Context, url string, _ time.Duration) error {
	f.url = url
	return f.err
}

func allowPrivateMCPTestURL(t *testing.T, raw string) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRATIA_MCP_ALLOWED_PRIVATE_HOSTS", u.Host)
}

func withFakeProber(t *testing.T, f *fakeSandboxProber) {
	t.Helper()
	prev := sandboxProberOverride
	sandboxProberOverride = f
	t.Cleanup(func() { sandboxProberOverride = prev })
}

func doProbeURLRequest(t *testing.T, url string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"url":"` + url + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sandboxes/probe-url", strings.NewReader(body))
	rec := httptest.NewRecorder()
	ProbeSandboxURL(rec, req)
	return rec
}

func decodeProbeResponse(t *testing.T, rec *httptest.ResponseRecorder) sandboxProbeResult {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Probe sandboxProbeResult `json:"probe"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode probe response: %v", err)
	}
	return out.Probe
}

func TestProbeSandboxURL_Reachable(t *testing.T) {
	fake := &fakeSandboxProber{}
	withFakeProber(t, fake)
	rec := doProbeURLRequest(t, "http://127.0.0.1:9100/mcp/")
	result := decodeProbeResponse(t, rec)
	if !result.Reachable {
		t.Fatalf("expected reachable, got %+v", result)
	}
	if result.URL != "http://127.0.0.1:9100/mcp" {
		t.Fatalf("trailing slash should be trimmed, got %q", result.URL)
	}
	if fake.url != "http://127.0.0.1:9100/mcp" {
		t.Fatalf("prober got %q", fake.url)
	}
	if result.LastCheck == "" {
		t.Fatal("last_checked must be set")
	}
}

func TestProbeSandboxURL_UnreachableIsInBand(t *testing.T) {
	fake := &fakeSandboxProber{err: errors.New("connection refused")}
	withFakeProber(t, fake)
	rec := doProbeURLRequest(t, "http://127.0.0.1:1/mcp")
	result := decodeProbeResponse(t, rec)
	if result.Reachable {
		t.Fatal("expected reachable=false")
	}
	if result.Error == "" || !strings.Contains(result.Error, "auth-required remote endpoints cannot be probed") {
		t.Fatalf("expected sanitized probe error with auth limitation, got %q", result.Error)
	}
}

func TestProbeSandboxURL_MissingOrBadBody(t *testing.T) {
	withFakeProber(t, &fakeSandboxProber{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sandboxes/probe-url", strings.NewReader("not-json"))
	rec := httptest.NewRecorder()
	ProbeSandboxURL(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad body, got %d", rec.Code)
	}
	rec = doProbeURLRequest(t, "   ")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty url, got %d", rec.Code)
	}
}

func TestMergeSandboxProbeConfig_PreservesOtherKeys(t *testing.T) {
	result := sandboxProbeResult{URL: "http://x", Reachable: true, LatencyMs: 12, LastCheck: "2026-10-04T00:00:00Z"}
	merged := mergeSandboxProbeConfig([]byte(`{"replicas":2,"probe":{"state":"old"}}`), result)
	var cfg map[string]interface{}
	if err := json.Unmarshal(merged, &cfg); err != nil {
		t.Fatalf("merge output must be JSON: %v", err)
	}
	if cfg["replicas"] != float64(2) {
		t.Fatalf("replicas must survive merge: %v", cfg)
	}
	probe := SandboxProbeFromConfig(merged)
	if probe == nil || !probe.Reachable || probe.LatencyMs != 12 {
		t.Fatalf("probe roundtrip failed: %+v", probe)
	}
}

func TestMergeSandboxProbeConfig_NilAndBrokenInput(t *testing.T) {
	result := sandboxProbeResult{URL: "http://x", Reachable: false, Error: "boom", LastCheck: "now"}
	merged := mergeSandboxProbeConfig(nil, result)
	probe := SandboxProbeFromConfig(merged)
	if probe == nil || probe.Reachable || probe.Error != "boom" {
		t.Fatalf("expected unreachable probe from nil config, got %+v", probe)
	}
	// Unreachable also round-trips through config on broken existing JSON.
	merged = mergeSandboxProbeConfig([]byte(`{broken`), result)
	if probe = SandboxProbeFromConfig(merged); probe == nil || probe.Reachable {
		t.Fatalf("expected probe over broken config, got %+v", probe)
	}
}

func TestSandboxProbeFromConfig_Empty(t *testing.T) {
	if SandboxProbeFromConfig(nil) != nil {
		t.Fatal("nil config must yield nil probe")
	}
	if SandboxProbeFromConfig([]byte(`{}`)) != nil {
		t.Fatal("config without probe must yield nil")
	}
}

// TestProbeSandboxURL_RealProber exercises the production adapter
// (toolsSandboxProber → tools.ProbeMCPServer) against a live MCP mock.
func TestProbeSandboxURL_RealProber(t *testing.T) {
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "test-probe-key")
	previous := sandboxProberOverride
	sandboxProberOverride = nil // restore the real prober
	t.Cleanup(func() { sandboxProberOverride = previous })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get(tools.HeaderMCPKey); got != "" {
			t.Errorf("probe must not send shared MCP key, got %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("probe must not send URL userinfo as Authorization, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"probe","result":{"protocolVersion":"2025-03-26","capabilities":{},"serverInfo":{"name":"mock","version":"1"}}}`))
	}))
	defer srv.Close()
	allowPrivateMCPTestURL(t, srv.URL)
	result := decodeProbeResponse(t, doProbeURLRequest(t, srv.URL))
	if !result.Reachable || result.LatencyMs < 0 {
		t.Fatalf("expected reachable via real prober, got %+v", result)
	}
}

func TestProbeSandboxURL_SanitizesStoredURLAndError(t *testing.T) {
	t.Setenv("GRATIA_MCP_PUBLISH_KEY", "shared-secret")
	previous := sandboxProberOverride
	sandboxProberOverride = nil
	t.Cleanup(func() { sandboxProberOverride = previous })
	secretURLUser := "url-user"
	secretURLPassword := "url-password"
	secretQuery := "query-secret"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get(tools.HeaderMCPKey) != "" {
			t.Errorf("unauthenticated probe sent auth headers: %v", r.Header)
		}
		http.Error(w, "failed at https://remote.invalid/?token=server-secret", http.StatusBadGateway)
	}))
	defer srv.Close()
	allowPrivateMCPTestURL(t, srv.URL)

	inputURL := strings.Replace(srv.URL, "http://", "http://"+secretURLUser+":"+secretURLPassword+"@", 1) + "/mcp?token=" + secretQuery
	result := decodeProbeResponse(t, doProbeURLRequest(t, inputURL))
	if result.Reachable {
		t.Fatal("expected 502 probe to be unreachable")
	}
	if result.URL != strings.TrimRight(srv.URL, "/")+"/mcp" {
		t.Fatalf("probe result URL not sanitized: %q", result.URL)
	}
	serialized, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	for _, secret := range []string{secretURLUser, secretURLPassword, secretQuery, "server-secret", "shared-secret"} {
		if strings.Contains(string(serialized), secret) {
			t.Fatalf("stored/returned probe result exposed %q: %s", secret, serialized)
		}
	}
}

// chiRouteContext fakes the chi URL params for direct handler tests.
func chiRouteContext(t *testing.T, key, value string) context.Context {
	t.Helper()
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return context.WithValue(context.Background(), chi.RouteCtxKey, rctx)
}

func TestProbeSandbox_PersistsProbeState(t *testing.T) {
	initDB(t)
	q := db.New(db.Pool)
	fake := &fakeSandboxProber{err: errors.New("dial tcp: connection refused")}
	withFakeProber(t, fake)
	sb, err := q.CreateSandbox(t.Context(), db.CreateSandboxParams{
		Name:            "probe-e2e-" + time.Now().UTC().Format("150405.000"),
		RuntimeLanguage: "python",
		Status:          "draft",
		InternalBaseURL: pgtype.Text{String: "http://probe-user:probe-password@127.0.0.1:1/mcp?token=probe-secret", Valid: true},
		Config:          []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("create sandbox: %v", err)
	}
	t.Cleanup(func() { _ = q.DeleteSandbox(context.Background(), sb.ID) })

	req := httptest.NewRequest(http.MethodPost, "/api/v1/sandboxes/"+sb.ID.String()+"/probe", nil).WithContext(chiRouteContext(t, "id", sb.ID.String()))
	rec := httptest.NewRecorder()
	ProbeSandbox(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	for _, secret := range []string{"probe-user", "probe-password", "probe-secret"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Fatalf("probe response disclosed URL secret %q: %s", secret, rec.Body.String())
		}
	}
	updated, err := q.GetSandboxByID(t.Context(), sb.ID)
	if err != nil {
		t.Fatalf("reload sandbox: %v", err)
	}
	probe := SandboxProbeFromConfig(updated.Config)
	if probe == nil || probe.Reachable || probe.Error == "" {
		t.Fatalf("unreachable probe must be persisted, got %+v (config=%s)", probe, updated.Config)
	}

	// Sandbox without URL → 400, nothing stored.
	sb2, err := q.CreateSandbox(t.Context(), db.CreateSandboxParams{Name: "probe-nourl-" + time.Now().UTC().Format("150405.000"), RuntimeLanguage: "python", Status: "draft", Config: []byte(`{}`)})
	if err != nil {
		t.Fatalf("create sandbox2: %v", err)
	}
	t.Cleanup(func() { _ = q.DeleteSandbox(context.Background(), sb2.ID) })
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/sandboxes/"+sb2.ID.String()+"/probe", nil).WithContext(chiRouteContext(t, "id", sb2.ID.String()))
	rec2 := httptest.NewRecorder()
	ProbeSandbox(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for sandbox without URL, got %d", rec2.Code)
	}
}
