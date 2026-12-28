// Package operatorsidecar serves the Docker sandbox operator HTTP API (GRATIA_ROLE=sandbox-operator).
package operatorsidecar

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"gratia/internal/sandbox/operator"
)

// Run starts the sandbox-operator HTTP listener.
func Run() {
	op, err := operator.NewDockerOperatorFromEnv()
	if err != nil {
		log.Fatalf("[sandbox-operator] %v", err)
	}
	ws, err := operator.NewDockerWorkspaceRuntimeFromEnv()
	if err != nil {
		log.Fatalf("[sandbox-operator] workspace runtime: %v", err)
	}
	token := strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_TOKEN"))
	if token == "" {
		log.Fatalf("[sandbox-operator] GRATIA_SANDBOX_OPERATOR_TOKEN is required")
	}
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8090"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/v1/", authMiddleware(token, NewV1Handler(op, ws)))
	addr := ":" + port
	log.Printf("[sandbox-operator] listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[sandbox-operator] %v", err)
	}
}

func authMiddleware(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(strings.TrimSpace(r.Header.Get("Authorization")), "Bearer ")
		if got == "" {
			got = strings.TrimSpace(r.Header.Get("X-Gratia-Operator-Token"))
		}
		if got != token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type v1Handler struct {
	op operator.Operator
	ws operator.WorkspaceRuntime
}

// NewV1Handler builds the authenticated /v1/ HTTP handler (exported for tests).
func NewV1Handler(op operator.Operator, ws operator.WorkspaceRuntime) http.Handler {
	h := &v1Handler{op: op, ws: ws}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/deploy", h.deploy)
	mux.HandleFunc("/v1/stop", h.stop)
	mux.HandleFunc("/v1/scale", h.scale)
	mux.HandleFunc("/v1/undeploy", h.undeploy)
	mux.HandleFunc("/v1/restart", h.restart)
	mux.HandleFunc("/v1/logs", h.logs)
	mux.HandleFunc("/v1/replicas", h.replicas)
	mux.HandleFunc("/v1/runtime-stats", h.runtimeStats)
	mux.HandleFunc("/v1/memory-sidecar/ensure", h.ensureMemorySidecar)
	h.registerWorkspaceRoutes(mux)
	return mux
}

func (h *v1Handler) ensureMemorySidecar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := operator.EnsureAIMemorySidecar(r.Context()); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *v1Handler) deploy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in operator.DeployInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	res, err := h.op.Deploy(r.Context(), in)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, res)
}

func (h *v1Handler) stop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name, err := readK8sName(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.op.Stop(r.Context(), name); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *v1Handler) scale(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		K8sName  string `json:"k8sName"`
		Replicas int32  `json:"replicas"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if err := h.op.Scale(r.Context(), body.K8sName, body.Replicas); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *v1Handler) undeploy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name, err := readK8sName(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.op.Undeploy(r.Context(), name); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *v1Handler) restart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name, err := readK8sName(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.op.Restart(r.Context(), name); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *v1Handler) logs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("k8sName"))
	if name == "" {
		http.Error(w, "k8sName required", http.StatusBadRequest)
		return
	}
	tail, _ := strconv.ParseInt(r.URL.Query().Get("tail"), 10, 64)
	text, err := h.op.Logs(r.Context(), name, tail)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"logs": text})
}

func (h *v1Handler) replicas(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("k8sName"))
	n, err := h.op.GetReplicas(r.Context(), name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]int32{"replicas": n})
}

func (h *v1Handler) runtimeStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("k8sName"))
	stats, err := h.op.RuntimeStats(r.Context(), name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, stats)
}

func readK8sName(r *http.Request) (string, error) {
	if r.Method == http.MethodPost && r.Body != nil {
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			if v := strings.TrimSpace(body["k8sName"]); v != "" {
				return v, nil
			}
		}
	}
	v := strings.TrimSpace(r.URL.Query().Get("k8sName"))
	if v == "" {
		return "", errString("k8sName required")
	}
	return v, nil
}

type errString string

func (e errString) Error() string { return string(e) }

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
