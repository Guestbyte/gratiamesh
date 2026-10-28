package handlers

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/knowledgesnap"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func knowledgeID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}

func ListKnowledgeSnapshots(w http.ResponseWriter, r *http.Request) {
	id, ok := knowledgeID(w, r)
	if !ok {
		return
	}
	snaps, err := knowledgesnap.List(r.Context(), storage.Default(), id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_snapshots", err)
		return
	}
	if snaps == nil {
		snaps = []knowledgesnap.Snapshot{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"snapshots": snaps})
}

func requireStorage(w http.ResponseWriter) bool {
	if storage.Default() == nil || !storage.Default().Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage not configured")
		return false
	}
	return true
}

func PostKnowledgeSnapshot(w http.ResponseWriter, r *http.Request) {
	id, ok := knowledgeID(w, r)
	if !ok || !requireStorage(w) {
		return
	}
	if err := jobs.Enqueue(r.Context(), db.New(db.Pool), jobs.KindKnowledgeEmbeddingSnapshot, map[string]string{
		"knowledge_id": id.String(),
	}, 3); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_snapshots", err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
}

func PostKnowledgeSnapshotRestore(w http.ResponseWriter, r *http.Request) {
	id, ok := knowledgeID(w, r)
	if !ok {
		return
	}
	version := chi.URLParam(r, "version")
	if version == "" {
		httpx.WriteError(w, http.StatusBadRequest, "version required")
		return
	}
	if !requireStorage(w) {
		return
	}
	q := db.New(db.Pool)
	err := knowledgesnap.CheckRestore(r.Context(), db.Pool, q, storage.Default(), id, version)
	if errors.Is(err, knowledgesnap.ErrModelMismatch) {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_snapshots", err)
		return
	}
	if err := jobs.Enqueue(r.Context(), q, jobs.KindKnowledgeEmbeddingRestore, map[string]string{
		"knowledge_id": id.String(),
		"version":      version,
	}, 3); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_snapshots", err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
}

func DeleteKnowledgeSnapshot(w http.ResponseWriter, r *http.Request) {
	id, ok := knowledgeID(w, r)
	if !ok || !requireStorage(w) {
		return
	}
	version := chi.URLParam(r, "version")
	if err := knowledgesnap.Delete(r.Context(), storage.Default(), id, version); err != nil {
		if strings.Contains(err.Error(), "not found") {
			httpx.WriteError(w, http.StatusNotFound, "snapshot not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/knowledge_snapshots", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func DownloadKnowledgeSnapshot(w http.ResponseWriter, r *http.Request) {
	id, ok := knowledgeID(w, r)
	if !ok || !requireStorage(w) {
		return
	}
	version := chi.URLParam(r, "version")
	body, err := knowledgesnap.Zip(r.Context(), storage.Default(), id, version)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			httpx.WriteError(w, http.StatusNotFound, "snapshot not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/knowledge_snapshots", err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="knowledge-embeddings.zip"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func ImportKnowledgeSnapshot(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid multipart body")
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "file required")
		return
	}
	defer f.Close()
	body, err := io.ReadAll(f)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "read bundle")
		return
	}
	man, rows, err := knowledgesnap.OpenZip(body)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := knowledgesnap.Import(r.Context(), db.Pool, db.New(db.Pool), r.FormValue("name"), man, rows)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_snapshots", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}
