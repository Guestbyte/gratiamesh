package agentmemory

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHTTPProvisionerHappyPath(t *testing.T) {
	var mu sync.Mutex
	calls := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer root-test") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/admin/users" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
			return
		case r.URL.Path == "/admin/api-credentials" && r.Method == http.MethodPost:
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "aim_test_key_abc"})
			return
		case r.URL.Path == "/admin/write-page":
			w.WriteHeader(http.StatusOK)
			return
		case r.URL.Path == "/admin/projects/access":
			w.WriteHeader(http.StatusOK)
			return
		case strings.HasSuffix(r.URL.Path, "/grant"):
			w.WriteHeader(http.StatusOK)
			return
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	p := &httpProvisioner{baseURL: srv.URL, rootToken: "root-test"}
	ctx := context.Background()
	require.NoError(t, p.EnsureMemoryProject(ctx, "default", "memory-demo"))
	key, err := p.EnsureAgentCredential(ctx, "agent-abc")
	require.NoError(t, err)
	require.Equal(t, "aim_test_key_abc", key)
	require.NoError(t, p.GrantProject(ctx, "agent-abc", "default", "memory-demo", "write"))
	require.GreaterOrEqual(t, len(calls), 4)
}

func TestResolveProvisionModeDefaultsHTTP(t *testing.T) {
	require.Equal(t, ProvisionHTTPAdmin, ResolveProvisionMode(RuntimeConfig{BackendURL: "http://ai-memory:49374"}))
	require.Equal(t, ProvisionDockerCLI, ResolveProvisionMode(RuntimeConfig{DockerContainer: "c", ProvisionMode: "docker_cli"}))
}
