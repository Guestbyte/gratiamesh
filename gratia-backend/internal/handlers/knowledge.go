package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/guardrails"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
	"gratia/internal/resourceacl"
	"gratia/internal/slugutil"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// KnowledgeIngestFormatsResponse documents supported ingest extensions per source type.
type KnowledgeIngestFormatsResponse struct {
	S3Sync     []string `json:"s3_sync"`
	FileUpload []string `json:"file_upload"`
	S3Note     string   `json:"s3_note"`
	FilesNote  string   `json:"files_note"`
}

// KnowledgeIngestFormats returns extensions ingested for S3 sync vs file upload.
func KnowledgeIngestFormats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(KnowledgeIngestFormatsResponse{
		S3Sync:     knowledgesvc.SyncableFileSuffixes(),
		FileUpload: knowledgesvc.UploadFileSuffixes(),
		S3Note:     "Only objects with these extensions are listed and ingested from S3/SharePoint/Drive/Git sync. Archives and notebooks are ignored. Images require mode internal + OCR vision.",
		FilesNote:  "Plain text and Markdown are read directly. Office/PDF use the collection extraction mode. Images (png/jpeg/webp/gif) need mode internal with OCR enabled.",
	})
}

type CreateKnowledgeRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	SourceType  string `json:"source_type,omitempty"`
	S3Prefix    string `json:"s3_prefix,omitempty"`
	S3Bucket    string `json:"s3_bucket,omitempty"`
}

// UpdateKnowledgeRequest is the body accepted by PUT /api/v1/knowledge/{id}.
// Only metadata fields are mutable here; documents/source are managed via
// dedicated endpoints. embedding_llm_id can be changed and triggers a
// synchronous full reindex when it differs from the existing value.
// ExtractionMode is a pointer so the absence of the field is a no-op; a
// change to a non-inherit value is surfaced via ReextractRequired so the
// UI can prompt the user to enqueue a re-extraction.
type UpdateKnowledgeRequest struct {
	Name                    string          `json:"name"`
	Slug                    string          `json:"slug,omitempty"`
	Description             string          `json:"description,omitempty"`
	EmbeddingLLMID          string          `json:"embedding_llm_id,omitempty"`
	SyncSchedule            *string         `json:"sync_schedule,omitempty"`
	S3Prefix                *string         `json:"s3_prefix,omitempty"`
	S3Bucket                *string         `json:"s3_bucket,omitempty"`
	S3InlineConfig          json.RawMessage `json:"s3_inline_config,omitempty"`
	DriveInlineConfig       json.RawMessage `json:"drive_inline_config,omitempty"`
	DriveFolderID           *string         `json:"drive_folder_id,omitempty"`
	GitInlineConfig         json.RawMessage `json:"git_inline_config,omitempty"`
	GitPathPrefix           *string         `json:"git_path_prefix,omitempty"`
	GitBranch               *string         `json:"git_branch,omitempty"`
	WebInlineConfig         json.RawMessage `json:"web_inline_config,omitempty"`
	GraphWriteEnabled       *bool           `json:"graph_write_enabled,omitempty"`
	GraphConfig             json.RawMessage `json:"graph_config,omitempty"`
	ExtractionMode          *string         `json:"extraction_mode,omitempty"`
	ExtractionOCRMode       *string         `json:"extraction_ocr_mode,omitempty"`
	DiscoveryProfile        *string         `json:"discovery_profile,omitempty"`
	ContainsPII             *bool           `json:"contains_pii,omitempty"`
	DataClassification      *string         `json:"data_classification,omitempty"`
	AzureBlobConnectionMode *string         `json:"azure_blob_connection_mode,omitempty"`
	AzureBlobInlineConfig   json.RawMessage `json:"azure_blob_inline_config,omitempty"`
	AzureBlobPrefix         *string         `json:"azure_blob_prefix,omitempty"`
	AzureBlobFilePattern    *string         `json:"azure_blob_file_pattern,omitempty"`
	DatasourceID            *string         `json:"datasource_id,omitempty"`
	SFTPInlineConfig        json.RawMessage `json:"sftp_inline_config,omitempty"`
	diFlagsRequest
}

// UpdateKnowledgeResponse extends the knowledge row with reindex feedback.
type UpdateKnowledgeResponse struct {
	db.GratiaKnowledge
	Reindexed         bool   `json:"reindexed"`
	ReindexQueued     bool   `json:"reindex_queued,omitempty"`
	EmbeddingWarning  string `json:"embedding_warning,omitempty"`
	DocumentCount     int64  `json:"document_count,omitempty"`
	ReextractRequired bool   `json:"reextract_required,omitempty"`
	// DIPaused is true when Data Intelligence is on but the DI LLM is not probed yet.
	DIPaused bool `json:"di_paused,omitempty"`
}

func ListKnowledge(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	items, err := queries.ListKnowledge(ctx, db.ListKnowledgeParams{
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", err)
		return
	}
	items, err = resourceacl.FilterKnowledge(ctx, queries, items)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", err)
		return
	}

	// Enrich with per-collection agent counts via a single query.
	rows, err := db.Pool.Query(ctx,
		"SELECT unnest(knowledge_ids) AS kid, COUNT(*) FROM gratia.agents GROUP BY kid")
	agentCounts := make(map[uuid.UUID]int64)
	if err == nil {
		for rows.Next() {
			var kid uuid.UUID
			var c int64
			if err := rows.Scan(&kid, &c); err == nil {
				agentCounts[kid] += c
			}
		}
		rows.Close()
	}

	dsConfigs := loadDatasourceS3Configs(ctx, queries)

	resp := make([]map[string]interface{}, len(items))
	for i, k := range items {
		m := map[string]interface{}{
			"id":                       k.ID,
			"name":                     k.Name,
			"slug":                     k.Slug,
			"description":              pgJSONText(k.Description),
			"source_type":              k.SourceType,
			"s3_prefix":                pgJSONText(k.S3Prefix),
			"s3_bucket":                pgJSONText(k.S3Bucket),
			"s3_connection_mode":       pgJSONText(k.S3ConnectionMode),
			"status":                   k.Status,
			"embedding_llm_id":         k.EmbeddingLLMID,
			"created_at":               pgJSONTime(k.CreatedAt),
			"updated_at":               pgJSONTime(k.UpdatedAt),
			"error_count":              k.ErrorCount,
			"last_error":               pgJSONText(k.LastError),
			"last_index_completed_at":  pgJSONTime(k.LastIndexCompletedAt),
			"last_index_duration_secs": k.LastIndexDurationSecs,
			"index_started_at":         pgJSONTime(k.IndexStartedAt),
			"sync_schedule":            pgJSONText(k.SyncSchedule),
			"last_synced_at":           pgJSONTime(k.LastSyncedAt),
			"next_sync_at":             pgJSONTime(k.NextSyncAt),
			"document_count":           0,
			"document_error_count":     0,
			"agent_count":              agentCounts[k.ID],
			"data_classification":      k.DataClassification,
			"contains_pii":             k.ContainsPii,
			"discovery_profile":        k.DiscoveryProfile,
			"di_enabled":               k.DiEnabled,
			"di_auto_create_dp":        k.DiAutoCreateDp,
			"di_schema_drift_on_sync":  k.DiSchemaDriftOnSync,
			"di_llm_id":                k.DiLLMID,
			"di_llm_probed":            k.DiLLMProbed,
		}
		if k.SourceType == "s3" {
			loc := knowledgesvc.S3DisplayLocationFor(ctx, queries, k, dsConfigs)
			m["s3_display_bucket"] = loc.Bucket
			m["s3_display_prefix"] = loc.Prefix
			m["s3_connection_mode"] = loc.Mode
		}
		if k.SourceType == "drive" {
			loc := knowledgesvc.DriveDisplayLocationFor(ctx, queries, k)
			m["drive_connection_mode"] = loc.Mode
			m["drive_folder_id"] = loc.FolderID
			if loc.Datasource != "" {
				m["drive_datasource_name"] = loc.Datasource
			}
		}
		if k.SourceType == "git" {
			loc := knowledgesvc.GitDisplayLocationFor(ctx, queries, k)
			m["git_connection_mode"] = loc.Mode
			m["git_path_prefix"] = loc.PathPrefix
			m["git_branch"] = loc.Branch
			m["git_display_repo"] = loc.RepoURL
			if loc.Datasource != "" {
				m["git_datasource_name"] = loc.Datasource
			}
		}
		resp[i] = m
	}

	// Batch document counts.
	if len(items) > 0 {
		ids := make([]uuid.UUID, len(items))
		for i, k := range items {
			ids[i] = k.ID
		}
		rows2, err := db.Pool.Query(ctx,
			`SELECT knowledge_id,
			        COUNT(*)::bigint AS total,
			        COUNT(*) FILTER (WHERE status = 'ready')::bigint AS ready_n,
			        COUNT(*) FILTER (WHERE status = 'error')::bigint AS error_n,
			        COUNT(*) FILTER (WHERE status = 'pending')::bigint AS pending_n,
			        COUNT(*) FILTER (WHERE status IN ('extracting','embedding','chunking'))::bigint AS processing_n
			 FROM gratia.knowledge_documents
			 WHERE knowledge_id = ANY($1)
			 GROUP BY knowledge_id`,
			ids)
		docStats := make(map[uuid.UUID]struct {
			total, ready, errN, pending, processing int64
		})
		if err == nil {
			for rows2.Next() {
				var kid uuid.UUID
				var total, readyN, errorN, pendingN, processingN int64
				if err := rows2.Scan(&kid, &total, &readyN, &errorN, &pendingN, &processingN); err == nil {
					docStats[kid] = struct {
						total, ready, errN, pending, processing int64
					}{total, readyN, errorN, pendingN, processingN}
				}
			}
			rows2.Close()
		}
		pendingIngest := make(map[uuid.UUID]int64)
		rows3, err := db.Pool.Query(ctx,
			`SELECT kid, SUM(n)::bigint FROM (
			   SELECT d.knowledge_id AS kid, COUNT(*)::bigint AS n
			   FROM gratia.background_jobs j
			   INNER JOIN gratia.knowledge_documents d ON d.id = (j.args->>'document_id')::uuid
			   WHERE d.knowledge_id = ANY($1)
			     AND j.kind = 'IngestKnowledgeDocumentJob'
			     AND j.status IN ('pending', 'running')
			   GROUP BY d.knowledge_id
			   UNION ALL
			   SELECT (j.args->>'knowledge_id')::uuid AS kid, COUNT(*)::bigint AS n
			   FROM gratia.background_jobs j
			   WHERE (j.args->>'knowledge_id')::uuid = ANY($1)
			     AND j.kind = 'ReindexKnowledgeJob'
			     AND j.status IN ('pending', 'running')
			   GROUP BY 1
			 ) t GROUP BY kid`,
			ids)
		if err == nil {
			for rows3.Next() {
				var kid uuid.UUID
				var n int64
				if err := rows3.Scan(&kid, &n); err == nil {
					pendingIngest[kid] = n
				}
			}
			rows3.Close()
		}
		for i := range resp {
			kid := items[i].ID
			if items[i].SourceType == "graph" {
				if n, err := queries.CountGraphNodes(ctx, kid); err == nil {
					resp[i]["node_count"] = n
				}
				if e, err := queries.CountGraphEdges(ctx, kid); err == nil {
					resp[i]["edge_count"] = e
				}
				resp[i]["graph_write_enabled"] = items[i].GraphWriteEnabled
			}
			st := docStats[kid]
			syncSched := ""
			if s, ok := pgJSONText(items[i].SyncSchedule).(string); ok {
				syncSched = s
			}
			resp[i]["document_count"] = st.total
			resp[i]["document_error_count"] = st.errN
			resp[i]["status"] = knowledgesvc.ComputeKnowledgeDisplayStatus(knowledgesvc.KnowledgeStatusInput{
				StoredStatus:      items[i].Status,
				Total:             st.total,
				Ready:             st.ready,
				ErrorCount:        st.errN,
				PendingDocs:       st.pending,
				ProcessingDocs:    st.processing,
				IndexActive:       knowledgesvc.IsKnowledgeIndexActive(items[i]),
				PendingIngestJobs: pendingIngest[kid],
				SourceType:        items[i].SourceType,
				SyncSchedule:      syncSched,
				NextSyncAt:        items[i].NextSyncAt,
			})
		}
		storageStats, err := knowledgesvc.StorageStatsForKnowledgeIDs(ctx, queries, ids)
		if err == nil {
			for i := range resp {
				kid := items[i].ID
				if stats, ok := storageStats[kid]; ok {
					resp[i]["storage"] = stats
				}
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func CreateKnowledge(w http.ResponseWriter, r *http.Request) {
	CreateKnowledgeCollection(w, r)
}

func GetKnowledge(w http.ResponseWriter, r *http.Request) {
	GetKnowledgeDetail(w, r)
}

// UpdateKnowledge edits the metadata of an existing knowledge collection.
// It preserves source_type/s3_*/status/extracted_text (those are managed by
// upload/sync/reindex flows). When embedding_llm_id changes, the collection
// is fully reindexed synchronously so vector dimensions stay consistent.
func UpdateKnowledge(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req UpdateKnowledgeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	current, err := queries.GetKnowledgeByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	slugArg := pgtype.Text{}
	if s := strings.TrimSpace(req.Slug); s != "" {
		slugArg = pgtype.Text{String: slugutil.Normalize(s, "knowledge"), Valid: true}
	}

	if current.SourceType == "graph" {
		writeEnabled := current.GraphWriteEnabled
		if req.GraphWriteEnabled != nil {
			writeEnabled = *req.GraphWriteEnabled
		}
		graphConfig := current.GraphConfig
		if len(req.GraphConfig) > 0 {
			graphConfig = req.GraphConfig
		}
		k, err := queries.UpdateGraphKnowledgeSettings(ctx, db.UpdateGraphKnowledgeSettingsParams{
			ID:                id,
			Name:              req.Name,
			Slug:              slugArg,
			Description:       pgtype.Text{String: req.Description, Valid: req.Description != ""},
			GraphWriteEnabled: writeEnabled,
			GraphConfig:       graphConfig,
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/knowledge", err)
			return
		}
		k, err = persistKnowledgeDataPolicy(ctx, queries, id, k, req)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/knowledge", err)
			return
		}
		nodeCount, _ := queries.CountGraphNodes(ctx, id)
		edgeCount, _ := queries.CountGraphEdges(ctx, id)
		resp := UpdateKnowledgeResponse{GratiaKnowledge: k, DocumentCount: nodeCount + edgeCount}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	applyReq := knowledgesvc.CollectionUpdateRequest{
		Name:              req.Name,
		Slug:              req.Slug,
		Description:       req.Description,
		EmbeddingLLMID:    req.EmbeddingLLMID,
		SyncSchedule:      req.SyncSchedule,
		S3Prefix:          req.S3Prefix,
		S3Bucket:          req.S3Bucket,
		S3InlineConfig:    req.S3InlineConfig,
		DriveInlineConfig: req.DriveInlineConfig,
		DriveFolderID:     req.DriveFolderID,
		GitInlineConfig:   req.GitInlineConfig,
		GitPathPrefix:     req.GitPathPrefix,
		GitBranch:         req.GitBranch,
		WebInlineConfig:   req.WebInlineConfig,
		GraphWriteEnabled: req.GraphWriteEnabled,
		GraphConfig:       req.GraphConfig,
		ExtractionMode:    req.ExtractionMode,
		ExtractionOCRMode: req.ExtractionOCRMode,
		DiscoveryProfile:  req.DiscoveryProfile,
	}
	updates, rerr := knowledgesvc.BuildSourceFieldUpdates(current, applyReq)
	if rerr != nil {
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, rerr)
		return
	}
	// embedding_llm_id validity against the catalog requires DB access,
	// so it stays in the handler while the rest of the apply is pure.
	if updates.EmbeddingChanged {
		if err := embedding.ValidateEmbeddingLLMID(ctx, queries, updates.Params.EmbeddingLLMID.UUID); err != nil {
			httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
			return
		}
	}

	k, err := queries.UpdateKnowledgeCollection(ctx, updates.Params)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", err)
		return
	}

	if current.SourceType == "azure_blob" {
		if patched, perr := patchAzureBlobKnowledgeConfig(ctx, queries, current, req); perr != nil {
			httpx.WriteErrorFromErr(w, http.StatusBadRequest, perr)
			return
		} else if patched != nil {
			k = *patched
		}
	}
	if current.SourceType == "sftp" {
		if patched, perr := patchSFTPKnowledgeConfig(ctx, queries, current, req); perr != nil {
			httpx.WriteErrorFromErr(w, http.StatusBadRequest, perr)
			return
		} else if patched != nil {
			k = *patched
		}
	}

	if updates.ScheduleChanged {
		schedStr := ""
		if updates.SyncSchedule.Valid {
			schedStr = updates.SyncSchedule.String
		}
		next := knowledgesvc.ComputeNextSyncAtAfterIndex(schedStr, current.LastIndexDurationSecs)
		if refreshed, err := queries.UpdateKnowledgeSyncSchedule(ctx, db.UpdateKnowledgeSyncScheduleParams{
			ID:           id,
			SyncSchedule: updates.SyncSchedule,
			NextSyncAt:   next,
		}); err == nil {
			k = refreshed
		}
	}

	if req.DIEnabled == nil && current.DiEnabled && updates.Params.DiscoveryProfile.Valid && updates.Params.DiscoveryProfile.String == "off" {
		off := false
		req.DIEnabled = &off
	}
	k, diOn, diErr := applyKnowledgeDI(ctx, queries, k, req.diFlagsRequest)
	if diErr != nil {
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, diErr)
		return
	}

	resp := UpdateKnowledgeResponse{GratiaKnowledge: k, ReextractRequired: updates.ReextractRequired}
	resp.DIPaused = k.DiEnabled && !k.DiLLMProbed
	if updates.Params.DiscoveryProfile.Valid || diOn {
		knowledgesvc.MaybeEnqueueDiscoverKnowledge(ctx, queries, id, "profile_change")
	}
	if updates.EmbeddingChanged {
		if err := knowledgesvc.EnqueueKnowledgeReindex(ctx, queries, id, "embedding_change"); err != nil {
			if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
				httpx.WriteError(w, http.StatusConflict, err.Error())
				return
			}
			httpx.WriteErrorFromErr(w, http.StatusUnprocessableEntity, err)
			return
		}
		resp.ReindexQueued = true
		if refreshed, err := queries.GetKnowledgeByID(ctx, id); err == nil {
			resp.GratiaKnowledge = refreshed
		}
	}

	if refreshed, perr := persistKnowledgeDataPolicy(ctx, queries, id, k, req); perr != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", perr)
		return
	} else {
		k = refreshed
		resp.GratiaKnowledge = k
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func persistKnowledgeDataPolicy(ctx context.Context, queries *db.Queries, id uuid.UUID, current db.GratiaKnowledge, req UpdateKnowledgeRequest) (db.GratiaKnowledge, error) {
	if req.ContainsPII == nil && req.DataClassification == nil {
		return current, nil
	}
	class := current.DataClassification
	contains := current.ContainsPii
	if req.DataClassification != nil {
		class = guardrails.NormalizeDataClassification(*req.DataClassification)
	}
	if req.ContainsPII != nil {
		contains = *req.ContainsPII
	}
	if err := queries.UpdateKnowledgeDataPolicy(ctx, db.UpdateKnowledgeDataPolicyParams{
		ID:                 id,
		DataClassification: class,
		ContainsPii:        contains,
	}); err != nil {
		return current, err
	}
	return queries.GetKnowledgeByID(ctx, id)
}

func DeleteKnowledge(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	storageKey, err := queries.DeleteKnowledge(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", err)
		return
	}
	if storageKey.Valid && storageKey.String != "" {
		_ = storage.Default().Delete(ctx, storageKey.String)
	}
	docs, _ := queries.ListKnowledgeDocuments(ctx, id)
	for _, d := range docs {
		if d.StorageKey.Valid && d.StorageKey.String != "" {
			_ = storage.Default().Delete(ctx, d.StorageKey.String)
		}
	}
	_ = storage.DeletePrefix(ctx, storage.Default(), storage.PrefixKnowledge+"/"+id.String())

	w.WriteHeader(http.StatusNoContent)
}

func loadDatasourceS3Configs(ctx context.Context, q *db.Queries) map[uuid.UUID]storage.InlineS3Config {
	out := make(map[uuid.UUID]storage.InlineS3Config)
	rows, err := q.ListDatasources(ctx)
	if err != nil {
		return out
	}
	for _, ds := range rows {
		kind := strings.ToLower(strings.TrimSpace(ds.Kind))
		if kind != "s3" && kind != "minio" {
			continue
		}
		var cfg storage.InlineS3Config
		if json.Unmarshal(ds.Config, &cfg) == nil {
			out[ds.ID] = cfg
		}
	}
	return out
}
