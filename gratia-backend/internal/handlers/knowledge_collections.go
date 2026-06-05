package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/graphsvc"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type CreateKnowledgeCollectionRequest struct {
	Name                string          `json:"name"`
	Description         string          `json:"description,omitempty"`
	SourceType          string          `json:"source_type"`
	FeedURL             string          `json:"feed_url,omitempty"`
	S3Prefix            string          `json:"s3_prefix,omitempty"`
	S3Bucket            string          `json:"s3_bucket,omitempty"`
	S3ConnectionMode    string          `json:"s3_connection_mode,omitempty"`
	DatasourceID        string          `json:"datasource_id,omitempty"`
	S3InlineConfig      json.RawMessage `json:"s3_inline_config,omitempty"`
	DriveConnectionMode string          `json:"drive_connection_mode,omitempty"`
	DriveInlineConfig   json.RawMessage `json:"drive_inline_config,omitempty"`
	DriveFolderID       string          `json:"drive_folder_id,omitempty"`
	GitConnectionMode   string          `json:"git_connection_mode,omitempty"`
	GitInlineConfig     json.RawMessage `json:"git_inline_config,omitempty"`
	GitPathPrefix       string          `json:"git_path_prefix,omitempty"`
	GitBranch           string          `json:"git_branch,omitempty"`
	WebInlineConfig     json.RawMessage `json:"web_inline_config,omitempty"`
	SyncSchedule        string          `json:"sync_schedule,omitempty"`
	EmbeddingLLMID      string          `json:"embedding_llm_id"`
	GraphConfig                 json.RawMessage `json:"graph_config,omitempty"`
	Microsoft365ConnectionMode  string          `json:"microsoft365_connection_mode,omitempty"`
	Microsoft365InlineConfig    json.RawMessage `json:"microsoft365_inline_config,omitempty"`
	Microsoft365FolderPath      string          `json:"microsoft365_folder_path,omitempty"`
	Microsoft365FilePattern     string          `json:"microsoft365_file_pattern,omitempty"`
	Microsoft365Recursive       *bool           `json:"microsoft365_recursive,omitempty"`
}

type KnowledgeDetailResponse struct {
	db.GratiaKnowledge
	DocumentCount int64                        `json:"document_count"`
	AgentCount    int64                        `json:"agent_count"`
	Documents     []db.GratiaKnowledgeDocument `json:"documents,omitempty"`
}

func CreateKnowledgeCollection(w http.ResponseWriter, r *http.Request) {
	var req CreateKnowledgeCollectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	sourceType := strings.TrimSpace(req.SourceType)
	if sourceType == "" {
		httpx.WriteError(w, http.StatusBadRequest, "source_type required")
		return
	}
	if sourceType != "files" && sourceType != "s3" && sourceType != "drive" && sourceType != "git" && sourceType != "web" && sourceType != "rss" && sourceType != "graph" && sourceType != "microsoft365" {
		httpx.WriteError(w, http.StatusBadRequest, "source_type must be files, s3, drive, git, web, rss, graph, or microsoft365")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	var embeddingLLMID uuid.UUID
	if sourceType != "graph" {
		var err error
		embeddingLLMID, err = uuid.Parse(strings.TrimSpace(req.EmbeddingLLMID))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "embedding_llm_id required (UUID of an embeddings LLM)")
			return
		}
		if err := embedding.ValidateEmbeddingLLMID(ctx, queries, embeddingLLMID); err != nil {
			httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
			return
		}
	}

	if sourceType == "graph" {
		graphConfig := []byte("{}")
		if len(req.GraphConfig) > 0 {
			var probe graphsvc.Config
			if err := json.Unmarshal(req.GraphConfig, &probe); err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "invalid graph_config")
				return
			}
			graphConfig = req.GraphConfig
		}
		k, err := queries.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
			Name:        req.Name,
			Description: pgtype.Text{String: req.Description, Valid: req.Description != ""},
			GraphConfig: graphConfig,
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(k)
		return
	}

	s3Prefix := knowledgesvc.NormalizePrefix(req.S3Prefix)
	s3Bucket := pgtype.Text{String: strings.TrimSpace(req.S3Bucket), Valid: req.S3Bucket != ""}
	connMode := pgtype.Text{}
	driveConnMode := pgtype.Text{}
	gitConnMode := pgtype.Text{}
	var datasourceID uuid.NullUUID
	var inlineConfig []byte
	var driveInline []byte
	var gitInline []byte
	var webInline []byte
	m365ConnMode := pgtype.Text{}
	var m365Inline []byte
	m365Folder := pgtype.Text{String: strings.TrimSpace(req.Microsoft365FolderPath), Valid: strings.TrimSpace(req.Microsoft365FolderPath) != ""}
	m365Pattern := strings.TrimSpace(req.Microsoft365FilePattern)
	if m365Pattern == "" {
		m365Pattern = "*"
	}
	m365Recursive := true
	if req.Microsoft365Recursive != nil {
		m365Recursive = *req.Microsoft365Recursive
	}
	driveFolder := pgtype.Text{String: strings.TrimSpace(req.DriveFolderID), Valid: strings.TrimSpace(req.DriveFolderID) != ""}
	gitPathPrefix := pgtype.Text{String: strings.Trim(knowledgesvc.NormalizePrefix(req.GitPathPrefix), "/"), Valid: strings.TrimSpace(req.GitPathPrefix) != ""}
	gitBranch := pgtype.Text{String: strings.TrimSpace(req.GitBranch), Valid: strings.TrimSpace(req.GitBranch) != ""}

	if sourceType == "s3" {
		mode := strings.TrimSpace(req.S3ConnectionMode)
		if mode == "" {
			mode = "platform"
		}
		if mode == "platform" {
			var err error
			s3Prefix, err = knowledgesvc.ResolvePlatformCreatePrefix(s3Prefix, req.S3Bucket, req.Name)
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		var err error
		connMode, datasourceID, inlineConfig, err = knowledgesvc.ValidateS3CreateInput(
			req.S3ConnectionMode,
			s3Prefix,
			req.DatasourceID,
			req.S3InlineConfig,
		)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.TrimSpace(req.S3ConnectionMode) == "platform" || req.S3ConnectionMode == "" {
			if !s3Bucket.Valid || s3Bucket.String == "" {
				s3Bucket = pgtype.Text{String: storage.ConfigFromEnv().Bucket, Valid: true}
			}
			if storage.Default().Enabled() {
				_ = storage.Default().EnsureBucket(ctx)
				marker := s3Prefix + ".keep"
				_ = storage.Default().Put(ctx, marker, "text/plain", []byte{})
			}
		}
	}

	if sourceType == "drive" {
		var err error
		driveConnMode, datasourceID, driveInline, err = knowledgesvc.ValidateDriveCreateInput(
			req.DriveConnectionMode,
			req.DatasourceID,
			req.DriveInlineConfig,
		)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if sourceType == "git" {
		var err error
		gitConnMode, datasourceID, gitInline, err = knowledgesvc.ValidateGitCreateInput(
			req.GitConnectionMode,
			req.DatasourceID,
			req.GitInlineConfig,
		)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if sourceType == "web" {
		var err error
		webInline, err = knowledgesvc.ValidateWebCreateInput(req.WebInlineConfig)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if sourceType == "rss" {
		if err := knowledgesvc.ValidateRSSCreateInput(req.FeedURL); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if sourceType == "microsoft365" {
		var err error
		m365ConnMode, datasourceID, m365Inline, err = knowledgesvc.ValidateMicrosoft365CreateInput(
			req.Microsoft365ConnectionMode,
			req.DatasourceID,
			req.Microsoft365InlineConfig,
		)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	nextSync := knowledgesvc.ComputeNextSyncAt(strings.TrimSpace(req.SyncSchedule))
	if sourceType != "s3" && sourceType != "drive" && sourceType != "git" && sourceType != "web" && sourceType != "rss" && sourceType != "microsoft365" {
		nextSync = pgtype.Timestamptz{Valid: false}
	} else if trimmed := strings.TrimSpace(req.SyncSchedule); trimmed != "" {
		if err := knowledgesvc.ValidateSyncScheduleAgainstLastIndex(trimmed, 0); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	k, err := queries.CreateKnowledgeCollection(ctx, db.CreateKnowledgeCollectionParams{
		Name:             req.Name,
		Description:      pgtype.Text{String: req.Description, Valid: req.Description != ""},
		SourceType:       sourceType,
		S3Prefix:         pgtype.Text{String: strings.Trim(s3Prefix, "/"), Valid: s3Prefix != ""},
		S3Bucket:         s3Bucket,
		EmbeddingLLMID:   uuid.NullUUID{UUID: embeddingLLMID, Valid: true},
		S3ConnectionMode:    connMode,
		DatasourceID:        datasourceID,
		S3InlineConfig:      inlineConfig,
		DriveConnectionMode: driveConnMode,
		DriveInlineConfig:   driveInline,
		DriveFolderID:       driveFolder,
		GitConnectionMode:   gitConnMode,
		GitInlineConfig:     gitInline,
		GitPathPrefix:       gitPathPrefix,
		GitBranch:           gitBranch,
		WebInlineConfig:            webInline,
		Microsoft365ConnectionMode: m365ConnMode,
		Microsoft365InlineConfig:   m365Inline,
		Microsoft365FolderPath:     m365Folder,
		Microsoft365FilePattern:    m365Pattern,
		Microsoft365Recursive:      m365Recursive,
		SyncSchedule:               pgtype.Text{String: strings.TrimSpace(req.SyncSchedule), Valid: strings.TrimSpace(req.SyncSchedule) != ""},
		NextSyncAt:          nextSync,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
		return
	}

	if sourceType == "s3" {
		_ = knowledgesvc.EnqueueKnowledgeS3Sync(ctx, queries, k.ID, knowledgesvc.IndexTriggerInitialSync)
	}
	if sourceType == "drive" {
		_ = knowledgesvc.EnqueueKnowledgeDriveSync(ctx, queries, k.ID, knowledgesvc.IndexTriggerInitialSync)
	}
	if sourceType == "git" {
		_ = knowledgesvc.EnqueueKnowledgeGitSync(ctx, queries, k.ID, knowledgesvc.IndexTriggerInitialSync)
	}
	if sourceType == "web" {
		_ = knowledgesvc.EnqueueKnowledgeWebSync(ctx, queries, k.ID, knowledgesvc.IndexTriggerInitialSync)
	}
	if sourceType == "rss" {
		meta, _ := json.Marshal(map[string]string{"rss_feed_url": strings.TrimSpace(req.FeedURL)})
		_, _ = queries.UpdateKnowledge(ctx, db.UpdateKnowledgeParams{
			ID:       k.ID,
			Name:     k.Name,
			Status:   k.Status,
			Metadata: meta,
		})
		_ = knowledgesvc.EnqueueKnowledgeRSSSync(ctx, queries, k.ID, knowledgesvc.IndexTriggerInitialSync)
	}
	if sourceType == "microsoft365" {
		_ = knowledgesvc.EnqueueKnowledgeMicrosoft365Sync(ctx, queries, k.ID, knowledgesvc.IndexTriggerInitialSync)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(k)
}

func GetKnowledgeDetail(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	k, err := queries.GetKnowledgeByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = knowledgesvc.RefreshKnowledgeStatus(ctx, queries, id)
	k, _ = queries.GetKnowledgeByID(ctx, id)
	enrichedDocs, _ := knowledgesvc.EnrichedKnowledgeDocuments(ctx, queries, id)
	displayStatus, _ := knowledgesvc.DisplayStatusForKnowledge(ctx, queries, k)
	count, _ := queries.CountKnowledgeDocuments(ctx, id)

	var agentCount int64
	row := db.Pool.QueryRow(ctx, "SELECT COUNT(*) FROM gratia.agents WHERE $1 = ANY(knowledge_ids)", id)
	_ = row.Scan(&agentCount)

	payload := map[string]interface{}{}
	b, _ := json.Marshal(k)
	_ = json.Unmarshal(b, &payload)
	payload["status"] = displayStatus
	payload["document_count"] = count
	payload["agent_count"] = agentCount
	payload["documents"] = enrichedDocs
	if stats, err := knowledgesvc.StorageStatsForKnowledgeIDs(ctx, queries, []uuid.UUID{id}); err == nil {
		if s, ok := stats[id]; ok {
			payload["storage"] = s
		}
	}
	if k.SourceType == "s3" {
		loc := knowledgesvc.S3DisplayLocationFor(ctx, queries, k, nil)
		payload["s3_display_bucket"] = loc.Bucket
		payload["s3_display_prefix"] = loc.Prefix
		if len(k.S3InlineConfig) > 0 {
			var cfg map[string]interface{}
			if json.Unmarshal(k.S3InlineConfig, &cfg) == nil {
				if _, ok := cfg["aws_secret_access_key"]; ok && cfg["aws_secret_access_key"] != nil && cfg["aws_secret_access_key"] != "" {
					payload["s3_inline_has_secret"] = true
				}
				cfg["aws_secret_access_key"] = ""
				payload["s3_inline_config"] = cfg
			}
		}
		if k.DatasourceID.Valid {
			payload["datasource_id"] = k.DatasourceID.UUID
		}
	}
	if k.SourceType == "drive" {
		loc := knowledgesvc.DriveDisplayLocationFor(ctx, queries, k)
		payload["drive_connection_mode"] = loc.Mode
		payload["drive_folder_id"] = loc.FolderID
		if loc.Datasource != "" {
			payload["drive_datasource_name"] = loc.Datasource
		}
		if len(k.DriveInlineConfig) > 0 {
			var cfg map[string]interface{}
			if json.Unmarshal(k.DriveInlineConfig, &cfg) == nil {
				if sa, ok := cfg["service_account_json"].(map[string]interface{}); ok {
					if _, has := sa["private_key"]; has {
						payload["drive_inline_has_secret"] = true
					}
					sa["private_key"] = ""
					cfg["service_account_json"] = sa
				}
				payload["drive_inline_config"] = cfg
			}
		}
		if k.DatasourceID.Valid {
			payload["datasource_id"] = k.DatasourceID.UUID
		}
	}
	if k.SourceType == "git" {
		loc := knowledgesvc.GitDisplayLocationFor(ctx, queries, k)
		payload["git_connection_mode"] = loc.Mode
		payload["git_path_prefix"] = loc.PathPrefix
		payload["git_branch"] = loc.Branch
		payload["git_display_repo"] = loc.RepoURL
		if loc.Datasource != "" {
			payload["git_datasource_name"] = loc.Datasource
		}
		payload["git_last_commit_sha"] = pgJSONText(k.GitLastCommitSha)
		if len(k.GitInlineConfig) > 0 {
			var cfg map[string]interface{}
			if json.Unmarshal(k.GitInlineConfig, &cfg) == nil {
				if _, ok := cfg["user_pat"]; ok && cfg["user_pat"] != nil && cfg["user_pat"] != "" {
					payload["git_inline_has_secret"] = true
				}
				cfg["user_pat"] = ""
				payload["git_inline_config"] = cfg
			}
		}
		if k.DatasourceID.Valid {
			payload["datasource_id"] = k.DatasourceID.UUID
		}
	}
	if k.SourceType == "web" {
		loc := knowledgesvc.WebDisplayLocationFor(k)
		payload["web_seed_urls"] = loc.SeedURLs
		payload["web_sitemap_url"] = loc.SitemapURL
		payload["web_allowed_domains"] = loc.AllowedDomains
		payload["web_max_depth"] = loc.MaxDepth
		payload["web_max_pages"] = loc.MaxPages
		payload["web_last_crawl_at"] = pgJSONTime(k.WebLastCrawlAt)
		payload["web_page_count"] = k.WebPageCount
		if len(k.WebInlineConfig) > 0 {
			var cfg map[string]interface{}
			if json.Unmarshal(k.WebInlineConfig, &cfg) == nil {
				payload["web_inline_config"] = cfg
			}
		}
	}
	if k.SourceType == "rss" {
		info := knowledgesvc.RSSDisplayInfoFor(k)
		payload["rss_feed_url"] = info.FeedURL
		payload["rss_last_feed_at"] = info.LastFeedAt
		payload["rss_entry_count"] = info.EntryCount
	}
	if k.SourceType == "graph" {
		nodeCount, _ := queries.CountGraphNodes(ctx, id)
		edgeCount, _ := queries.CountGraphEdges(ctx, id)
		payload["node_count"] = nodeCount
		payload["edge_count"] = edgeCount
		payload["graph_write_enabled"] = k.GraphWriteEnabled
		payload["graph_config"] = json.RawMessage(k.GraphConfig)
	}
	if k.SourceType == "microsoft365" {
		loc := knowledgesvc.Microsoft365DisplayLocationFor(ctx, queries, k)
		payload["microsoft365_connection_mode"] = loc.Mode
		payload["microsoft365_folder_path"] = loc.FolderPath
		payload["microsoft365_file_pattern"] = loc.FilePattern
		payload["microsoft365_recursive"] = loc.Recursive
		payload["microsoft365_site_hostname"] = loc.SiteHostname
		payload["microsoft365_site_path"] = loc.SitePath
		if loc.Datasource != "" {
			payload["microsoft365_datasource_name"] = loc.Datasource
		}
		if len(k.Microsoft365InlineConfig) > 0 {
			var cfg map[string]interface{}
			if json.Unmarshal(k.Microsoft365InlineConfig, &cfg) == nil {
				if _, ok := cfg["client_secret"]; ok && cfg["client_secret"] != nil && cfg["client_secret"] != "" {
					payload["microsoft365_inline_has_secret"] = true
				}
				cfg["client_secret"] = ""
				payload["microsoft365_inline_config"] = cfg
			}
		}
		if k.DatasourceID.Valid {
			payload["datasource_id"] = k.DatasourceID.UUID
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

func ListKnowledgeIndexRuns(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	limit := int32(50)
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 32); err == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	if _, err := queries.GetKnowledgeByID(ctx, id); err != nil {
		http.NotFound(w, r)
		return
	}
	runs, err := queries.ListKnowledgeIndexRuns(ctx, db.ListKnowledgeIndexRunsParams{
		KnowledgeID: id,
		Limit:       limit,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
		return
	}
	out := make([]map[string]interface{}, 0, len(runs))
	for _, r := range runs {
		var details any
		if len(r.Details) > 0 {
			_ = json.Unmarshal(r.Details, &details)
		}
		if details == nil {
			details = map[string]interface{}{}
		}
		out = append(out, map[string]interface{}{
			"id":            r.ID,
			"knowledge_id":  r.KnowledgeID,
			"trigger":       r.Trigger,
			"owner":         pgJSONText(r.Owner),
			"status":        r.Status,
			"started_at":    pgJSONTime(r.StartedAt),
			"finished_at":   pgJSONTime(r.FinishedAt),
			"duration_secs": r.DurationSecs,
			"error_text":    pgJSONText(r.ErrorText),
			"details":       details,
			"created_at":    pgJSONTime(r.CreatedAt),
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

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
	res, err := knowledgesvc.SyncFromRSS(ctx, queries, id, knowledgesvc.IndexTriggerManualSync)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"imported": res.EntriesNew,
		"skipped":  res.EntriesDiscovered - res.EntriesNew,
		"enqueued": res.EntriesNew,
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
		DatasourceID             string          `json:"datasource_id,omitempty"`
		Microsoft365InlineConfig json.RawMessage `json:"microsoft365_inline_config,omitempty"`
		Microsoft365FolderPath   string          `json:"microsoft365_folder_path,omitempty"`
		Microsoft365FilePattern  string          `json:"microsoft365_file_pattern,omitempty"`
		Microsoft365Recursive    *bool           `json:"microsoft365_recursive,omitempty"`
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
