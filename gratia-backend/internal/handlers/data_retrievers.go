package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type DataRetrieverRequest struct {
	Name                string          `json:"name"`
	Type                string          `json:"type"`
	DatasourceID        uuid.UUID       `json:"datasource_id"`
	KnowledgeID         uuid.UUID       `json:"knowledge_id"`
	ContentColumns      json.RawMessage `json:"content_columns,omitempty"`
	Incremental         bool            `json:"incremental"`
	Enabled             bool            `json:"enabled"`
	SQLQuery            string          `json:"sql_query,omitempty"`
	IncrementalSQLQuery string          `json:"incremental_sql_query,omitempty"`
	FolderPath          string          `json:"folder_path,omitempty"`
	FilePattern         string          `json:"file_pattern,omitempty"`
	Recursive           bool            `json:"recursive"`
	CronExpression      string          `json:"cron_expression,omitempty"`
}

func ListDataRetrievers(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	items, err := queries.ListDataRetrievers(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/data_retrievers", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

func CreateDataRetriever(w http.ResponseWriter, r *http.Request) {
	var req DataRetrieverRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Name == "" || req.Type == "" || req.DatasourceID == uuid.Nil || req.KnowledgeID == uuid.Nil {
		httpx.WriteError(w, http.StatusBadRequest, "name, type, datasource_id, knowledge_id required")
		return
	}
	queries := db.New(db.Pool)
	dr, err := queries.CreateDataRetriever(r.Context(), db.CreateDataRetrieverParams{
		Name: req.Name, Type: req.Type, DatasourceID: req.DatasourceID, KnowledgeID: req.KnowledgeID,
		ContentColumns: []byte(req.ContentColumns), Incremental: req.Incremental, Enabled: req.Enabled,
		SQLQuery:            pgtype.Text{String: req.SQLQuery, Valid: req.SQLQuery != ""},
		IncrementalSQLQuery: pgtype.Text{String: req.IncrementalSQLQuery, Valid: req.IncrementalSQLQuery != ""},
		FolderPath:          pgtype.Text{String: req.FolderPath, Valid: req.FolderPath != ""},
		FilePattern:         pgtype.Text{String: req.FilePattern, Valid: req.FilePattern != ""},
		Recursive:           req.Recursive,
		CronExpression:      pgtype.Text{String: req.CronExpression, Valid: req.CronExpression != ""},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/data_retrievers", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(dr)
}

func GetDataRetriever(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	queries := db.New(db.Pool)
	dr, err := queries.GetDataRetrieverByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(dr)
}

func UpdateDataRetriever(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req DataRetrieverRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	queries := db.New(db.Pool)
	dr, err := queries.UpdateDataRetriever(r.Context(), db.UpdateDataRetrieverParams{
		ID: id, Name: req.Name, Type: req.Type, DatasourceID: req.DatasourceID, KnowledgeID: req.KnowledgeID,
		ContentColumns: []byte(req.ContentColumns), Incremental: req.Incremental, Enabled: req.Enabled,
		SQLQuery:            pgtype.Text{String: req.SQLQuery, Valid: req.SQLQuery != ""},
		IncrementalSQLQuery: pgtype.Text{String: req.IncrementalSQLQuery, Valid: req.IncrementalSQLQuery != ""},
		FolderPath:          pgtype.Text{String: req.FolderPath, Valid: req.FolderPath != ""},
		FilePattern:         pgtype.Text{String: req.FilePattern, Valid: req.FilePattern != ""},
		Recursive:           req.Recursive,
		CronExpression:      pgtype.Text{String: req.CronExpression, Valid: req.CronExpression != ""},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/data_retrievers", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(dr)
}

func DeleteDataRetriever(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := db.New(db.Pool).DeleteDataRetriever(r.Context(), id); err != nil {
		httpx.WriteInternalError(w, "handlers/data_retrievers", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SyncDataRetriever enqueues ingest for the linked knowledge (POC: reindex embeddings).
func SyncDataRetriever(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	dr, err := queries.GetDataRetrieverByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	_ = jobs.Enqueue(ctx, queries, jobs.KindReindexEmbeddings, map[string]interface{}{
		"knowledge_id": dr.KnowledgeID.String(),
	}, 3)
	_ = queries.UpdateDataRetrieverSyncState(ctx, db.UpdateDataRetrieverSyncStateParams{
		ID: id, LastSyncStatus: pgtype.Text{String: "pending", Valid: true},
		LastErrorMessage: pgtype.Text{Valid: false},
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "enqueued"})
}
