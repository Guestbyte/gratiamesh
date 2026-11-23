package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"gratia/internal/azuresearch"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func SyncKnowledgeS3(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	res, err := knowledgesvc.SyncFromS3Prefix(ctx, queries, id, 0, knowledgesvc.IndexTriggerManualSync)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// ProbeKnowledgeS3 tests S3 connectivity before create.
func ProbeKnowledgeS3(w http.ResponseWriter, r *http.Request) {
	var req struct {
		S3ConnectionMode string          `json:"s3_connection_mode"`
		DatasourceID     string          `json:"datasource_id,omitempty"`
		S3InlineConfig   json.RawMessage `json:"s3_inline_config,omitempty"`
		S3Bucket         string          `json:"s3_bucket,omitempty"`
		S3Prefix         string          `json:"s3_prefix,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	dsID := uuid.Nil
	if strings.TrimSpace(req.DatasourceID) != "" {
		var err error
		dsID, err = uuid.Parse(strings.TrimSpace(req.DatasourceID))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid datasource_id")
			return
		}
	}
	mode := strings.TrimSpace(req.S3ConnectionMode)
	if mode == "" {
		mode = "platform"
	}
	out, err := knowledgesvc.ProbeS3Connection(ctx, queries, mode, dsID, req.S3InlineConfig, req.S3Bucket, req.S3Prefix)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func SyncKnowledgeDrive(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	res, err := knowledgesvc.SyncFromDrive(ctx, queries, id, knowledgesvc.IndexTriggerManualSync)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// ProbeKnowledgeDrive tests Google Drive connectivity before create.
func ProbeKnowledgeDrive(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DriveConnectionMode string          `json:"drive_connection_mode"`
		DatasourceID        string          `json:"datasource_id,omitempty"`
		DriveInlineConfig   json.RawMessage `json:"drive_inline_config,omitempty"`
		DriveFolderID       string          `json:"drive_folder_id,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	dsID := uuid.Nil
	if strings.TrimSpace(req.DatasourceID) != "" {
		var err error
		dsID, err = uuid.Parse(strings.TrimSpace(req.DatasourceID))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid datasource_id")
			return
		}
	}
	out, err := knowledgesvc.ProbeDriveConnection(
		ctx, queries, req.DriveConnectionMode, dsID, req.DriveInlineConfig, req.DriveFolderID,
	)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func SyncKnowledgeGit(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	res, err := knowledgesvc.SyncFromGit(ctx, queries, id, knowledgesvc.IndexTriggerManualSync)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// ProbeKnowledgeGit tests Git connectivity before create.
func ProbeKnowledgeGit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GitConnectionMode string          `json:"git_connection_mode"`
		DatasourceID      string          `json:"datasource_id,omitempty"`
		GitInlineConfig   json.RawMessage `json:"git_inline_config,omitempty"`
		GitPathPrefix     string          `json:"git_path_prefix,omitempty"`
		GitBranch         string          `json:"git_branch,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	dsID := uuid.Nil
	if strings.TrimSpace(req.DatasourceID) != "" {
		var err error
		dsID, err = uuid.Parse(strings.TrimSpace(req.DatasourceID))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid datasource_id")
			return
		}
	}
	out, err := knowledgesvc.ProbeGitConnection(
		ctx, queries, req.GitConnectionMode, dsID, req.GitInlineConfig, req.GitPathPrefix, req.GitBranch,
	)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func SyncKnowledgeWeb(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	res, err := knowledgesvc.SyncFromWeb(ctx, queries, id, knowledgesvc.IndexTriggerManualSync)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func SyncKnowledgeRSS(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	if err := knowledgesvc.EnqueueKnowledgeRSSSync(ctx, queries, id, knowledgesvc.IndexTriggerManualSync); err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"requeued":     true,
		"knowledge_id": id,
		"job_kind":     "SyncKnowledgeRSSJob",
	})
}

// ProbeKnowledgeWeb tests web crawl connectivity before create.
func ProbeKnowledgeWeb(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WebInlineConfig json.RawMessage `json:"web_inline_config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	out, err := knowledgesvc.ProbeWebConfig(ctx, req.WebInlineConfig)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// ProbeKnowledgeRSS tests RSS feed connectivity before create.
func ProbeKnowledgeRSS(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FeedURL string `json:"feed_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	out, err := knowledgesvc.ProbeRSSFeed(ctx, req.FeedURL)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func SyncKnowledgeMicrosoft365(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	res, err := knowledgesvc.SyncFromMicrosoft365(ctx, queries, id, knowledgesvc.IndexTriggerManualSync)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// ProbeKnowledgeMicrosoft365 tests SharePoint Graph connectivity before create.
func ProbeKnowledgeMicrosoft365(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Microsoft365ConnectionMode string          `json:"microsoft365_connection_mode"`
		DatasourceID               string          `json:"datasource_id,omitempty"`
		Microsoft365InlineConfig   json.RawMessage `json:"microsoft365_inline_config,omitempty"`
		Microsoft365FolderPath     string          `json:"microsoft365_folder_path,omitempty"`
		Microsoft365FilePattern    string          `json:"microsoft365_file_pattern,omitempty"`
		Microsoft365Recursive      *bool           `json:"microsoft365_recursive,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	dsID := uuid.Nil
	if strings.TrimSpace(req.DatasourceID) != "" {
		var err error
		dsID, err = uuid.Parse(strings.TrimSpace(req.DatasourceID))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid datasource_id")
			return
		}
	}
	recursive := true
	if req.Microsoft365Recursive != nil {
		recursive = *req.Microsoft365Recursive
	}
	out, err := knowledgesvc.ProbeMicrosoft365Connection(
		ctx, queries, req.Microsoft365ConnectionMode, dsID, req.Microsoft365InlineConfig,
		req.Microsoft365FolderPath, req.Microsoft365FilePattern, recursive,
	)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func SyncKnowledgeAzureBlob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	res, err := knowledgesvc.SyncFromAzureBlob(ctx, queries, id, knowledgesvc.IndexTriggerManualSync)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func SyncKnowledgeSFTP(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	res, err := knowledgesvc.SyncFromSFTP(ctx, queries, id, knowledgesvc.IndexTriggerManualSync)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// ProbeKnowledgeSFTP tests SFTP connectivity before create.
func ProbeKnowledgeSFTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SFTPInlineConfig json.RawMessage `json:"sftp_inline_config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	out, err := knowledgesvc.ProbeSFTPConnection(r.Context(), req.SFTPInlineConfig)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_probes", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// ProbeKnowledgeAzureBlob tests Azure Blob connectivity before create.
func ProbeKnowledgeAzureBlob(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AzureBlobConnectionMode string          `json:"azure_blob_connection_mode"`
		DatasourceID            string          `json:"datasource_id,omitempty"`
		AzureBlobInlineConfig   json.RawMessage `json:"azure_blob_inline_config,omitempty"`
		AzureBlobPrefix         string          `json:"azure_blob_prefix,omitempty"`
		AzureBlobFilePattern    string          `json:"azure_blob_file_pattern,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	dsID := uuid.Nil
	if strings.TrimSpace(req.DatasourceID) != "" {
		var err error
		dsID, err = uuid.Parse(strings.TrimSpace(req.DatasourceID))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid datasource_id")
			return
		}
	}
	out, err := knowledgesvc.ProbeAzureBlobConnection(
		ctx, queries, req.AzureBlobConnectionMode, dsID, req.AzureBlobInlineConfig,
		req.AzureBlobPrefix, req.AzureBlobFilePattern,
	)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_probes", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// ProbeKnowledgeAzureSearch tests Azure AI Search connectivity before create.
func ProbeKnowledgeAzureSearch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AzureSearchConnectionMode string          `json:"azure_search_connection_mode"`
		DatasourceID              string          `json:"datasource_id,omitempty"`
		AzureSearchInlineConfig   json.RawMessage `json:"azure_search_inline_config,omitempty"`
		Query                     string          `json:"query,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	dsID := uuid.Nil
	if strings.TrimSpace(req.DatasourceID) != "" {
		var err error
		dsID, err = uuid.Parse(strings.TrimSpace(req.DatasourceID))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid datasource_id")
			return
		}
	}
	out, err := azuresearch.ProbeAzureSearchConnection(
		ctx, queries, req.AzureSearchConnectionMode, dsID, req.AzureSearchInlineConfig, req.Query,
	)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_probes", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
