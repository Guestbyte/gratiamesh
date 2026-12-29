package operatorsidecar

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/sandbox/operator"
)

func (h *v1Handler) registerWorkspaceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/v1/workspaces/create", h.wsCreate)
	mux.HandleFunc("/v1/workspaces/exec", h.wsExec)
	mux.HandleFunc("/v1/workspaces/cancel", h.wsCancel)
	mux.HandleFunc("/v1/workspaces/put-files", h.wsPutFiles)
	mux.HandleFunc("/v1/workspaces/get-file", h.wsGetFile)
	mux.HandleFunc("/v1/workspaces/list-files", h.wsListFiles)
	mux.HandleFunc("/v1/workspaces/delete", h.wsDelete)
	mux.HandleFunc("/v1/workspaces/list", h.wsList)
	mux.HandleFunc("/v1/workspaces/export-tar", h.wsExportTar)
	mux.HandleFunc("/v1/workspaces/import-tar", h.wsImportTar)
	mux.HandleFunc("/v1/workspaces/stats", h.wsStats)
	mux.HandleFunc("/v1/workspaces/health", h.wsHealth)
}

func (h *v1Handler) requireWS(w http.ResponseWriter) bool {
	if h.ws == nil || !h.ws.Enabled() {
		http.Error(w, "workspace runtime unavailable", http.StatusServiceUnavailable)
		return false
	}
	return true
}

func (h *v1Handler) wsCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	var in operator.WorkspaceCreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	id, err := h.ws.Create(r.Context(), in)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"runtime_id": id})
}

func (h *v1Handler) wsExec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	var in operator.WorkspaceExecInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	res, err := h.ws.Exec(r.Context(), in)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, res)
}

func (h *v1Handler) wsCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	var body struct {
		RuntimeID string `json:"runtime_id"`
		CommandID string `json:"command_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if err := h.ws.CancelExec(r.Context(), body.RuntimeID, body.CommandID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *v1Handler) wsPutFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	var in operator.WorkspacePutFilesInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if err := h.ws.PutFiles(r.Context(), in); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *v1Handler) wsGetFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	q := r.URL.Query()
	maxBytes, _ := strconv.ParseInt(q.Get("max_bytes"), 10, 64)
	data, err := h.ws.GetFile(r.Context(), strings.TrimSpace(q.Get("runtime_id")), q.Get("target"), q.Get("path"), maxBytes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"content_base64": base64.StdEncoding.EncodeToString(data)})
}

func (h *v1Handler) wsListFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	q := r.URL.Query()
	files, err := h.ws.ListFiles(r.Context(), strings.TrimSpace(q.Get("runtime_id")), q.Get("target"), q.Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]interface{}{"files": files})
}

func (h *v1Handler) wsDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	var body struct {
		RuntimeID string `json:"runtime_id"`
		Slot      int    `json:"slot"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if err := h.ws.Delete(r.Context(), body.RuntimeID, body.Slot); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *v1Handler) wsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	list, err := h.ws.List(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]interface{}{"workspaces": list})
}

func (h *v1Handler) wsExportTar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	rtID := r.URL.Query().Get("runtime_id")
	maxBytes, _ := strconv.ParseInt(r.URL.Query().Get("max_bytes"), 10, 64)
	data, err := h.ws.ExportWorkspaceTar(r.Context(), rtID, maxBytes)
	if err != nil {
		if errors.Is(err, operator.ErrSnapshotTooLarge) {
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]interface{}{"content_base64": base64.StdEncoding.EncodeToString(data)})
}

func (h *v1Handler) wsImportTar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	var body struct {
		RuntimeID     string `json:"runtime_id"`
		ContentBase64 string `json:"content_base64"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(body.ContentBase64)
	if err != nil {
		http.Error(w, "invalid base64", http.StatusBadRequest)
		return
	}
	if err := h.ws.ImportWorkspaceTar(r.Context(), body.RuntimeID, raw); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *v1Handler) wsStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	st, err := h.ws.Stats(r.Context(), r.URL.Query().Get("runtime_id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, st)
}

func (h *v1Handler) wsHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.requireWS(w) {
		return
	}
	if checker, ok := h.ws.(operator.WorkspaceHealthChecker); ok {
		writeJSON(w, checker.RuntimeHealth(r.Context()))
		return
	}
	writeJSON(w, operator.WorkspaceRuntimeHealth{EffectiveRuntime: h.ws.RuntimeName()})
}
