package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/knowledgesvc"
	"gratia/internal/slugutil"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("knowledge.create", actionCreateKnowledge)
	register("knowledge.update", actionUpdateKnowledge)
	register("knowledge.delete", actionDeleteKnowledge)
	register("knowledge.sync", actionSyncKnowledge)
	register("knowledge.documents", actionListKnowledgeDocuments)
}

func actionCreateKnowledge(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name           string          `json:"name"`
		Slug           string          `json:"slug"`
		Description    string          `json:"description"`
		SourceType     string          `json:"source_type"`
		EmbeddingLLMID string          `json:"embedding_llm_id"`
		S3Bucket       string          `json:"s3_bucket"`
		S3Prefix       string          `json:"s3_prefix"`
		SyncSchedule   string          `json:"sync_schedule"`
		GraphConfig    json.RawMessage `json:"graph_config"`
		Confirm        bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "knowledge.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	sourceType := strings.TrimSpace(params.SourceType)
	if name == "" || sourceType == "" {
		return "", fmt.Errorf("name and source_type are required")
	}
	slug := strings.TrimSpace(params.Slug)
	if slug == "" {
		slug = slugutil.FromName(name, "knowledge")
	} else {
		slug = slugutil.Normalize(slug, "knowledge")
	}
	switch sourceType {
	case "files", "s3", "graph":
	default:
		return "", fmt.Errorf("platform create supports source_type files|s3|graph (use API/CLI for drive/git/web/rss/microsoft365)")
	}

	if sourceType == "graph" {
		graphConfig := []byte("{}")
		if len(params.GraphConfig) > 0 && string(params.GraphConfig) != "null" {
			graphConfig = params.GraphConfig
		}
		k, err := queries.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
			Name:        name,
			Slug:        slug,
			Description: pgtype.Text{String: params.Description, Valid: params.Description != ""},
			GraphConfig: graphConfig,
		})
		if err != nil {
			return "", fmt.Errorf("create knowledge: %w", err)
		}
		audit.Record(ctx, queries, audit.Event{
			Action: "create", ResourceType: "knowledge",
			ResourceID: k.ID.String(), ResourceName: k.Name,
			Summary: "created graph knowledge via platform assistant",
		})
		return encodeJSON(map[string]interface{}{"created": true, "knowledge": knowledgeSummary(ctx, queries, k)})
	}

	embID, err := uuid.Parse(strings.TrimSpace(params.EmbeddingLLMID))
	if err != nil {
		return "", fmt.Errorf("embedding_llm_id required (UUID of an embeddings LLM)")
	}
	if err := embedding.ValidateEmbeddingLLMID(ctx, queries, embID); err != nil {
		return "", err
	}

	s3Prefix := knowledgesvc.NormalizePrefix(params.S3Prefix)
	s3Bucket := pgtype.Text{String: strings.TrimSpace(params.S3Bucket), Valid: strings.TrimSpace(params.S3Bucket) != ""}
	connMode := pgtype.Text{}
	var inlineConfig []byte
	if sourceType == "s3" {
		var verr error
		s3Prefix, verr = knowledgesvc.ResolvePlatformCreatePrefix(s3Prefix, params.S3Bucket, name)
		if verr != nil {
			return "", verr
		}
		connMode, _, inlineConfig, verr = knowledgesvc.ValidateS3CreateInput("platform", s3Prefix, "", nil)
		if verr != nil {
			return "", verr
		}
		if !s3Bucket.Valid || s3Bucket.String == "" {
			s3Bucket = pgtype.Text{String: storage.ConfigFromEnv().Bucket, Valid: true}
		}
		if storage.Default().Enabled() {
			_ = storage.Default().EnsureBucket(ctx)
			_ = storage.Default().Put(ctx, s3Prefix+".keep", "text/plain", []byte{})
		}
	}

	schedule := strings.TrimSpace(params.SyncSchedule)
	if schedule != "" {
		if err := knowledgesvc.ValidateSyncScheduleAgainstLastIndex(schedule, 0); err != nil {
			return "", err
		}
	}
	nextSync := knowledgesvc.ComputeNextSyncAt(schedule)
	if sourceType != "s3" {
		nextSync = pgtype.Timestamptz{Valid: false}
		schedule = ""
	}

	k, err := queries.CreateKnowledgeCollection(ctx, db.CreateKnowledgeCollectionParams{
		Name:                    name,
		Slug:                    slug,
		Description:             pgtype.Text{String: params.Description, Valid: params.Description != ""},
		SourceType:              sourceType,
		S3Prefix:                pgtype.Text{String: strings.Trim(s3Prefix, "/"), Valid: s3Prefix != ""},
		S3Bucket:                s3Bucket,
		EmbeddingLLMID:          uuid.NullUUID{UUID: embID, Valid: true},
		S3ConnectionMode:        connMode,
		S3InlineConfig:          inlineConfig,
		SyncSchedule:            pgtype.Text{String: schedule, Valid: schedule != ""},
		NextSyncAt:              nextSync,
		Microsoft365FilePattern: "*",
		Microsoft365Recursive:   true,
		ExtractionMode:          "inherit",
		DiscoveryProfile:        "off",
	})
	if err != nil {
		return "", fmt.Errorf("create knowledge: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "knowledge",
		ResourceID: k.ID.String(), ResourceName: k.Name,
		Summary: "created knowledge via platform assistant",
		Detail:  map[string]interface{}{"sourceType": sourceType},
	})
	return encodeJSON(map[string]interface{}{"created": true, "knowledge": knowledgeSummary(ctx, queries, k)})
}

func actionUpdateKnowledge(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID                string          `json:"id"`
		Name              string          `json:"name"`
		NewName           string          `json:"new_name"`
		Slug              string          `json:"slug"`
		Description       *string         `json:"description"`
		SyncSchedule      *string         `json:"sync_schedule"`
		S3Bucket          *string         `json:"s3_bucket"`
		S3Prefix          *string         `json:"s3_prefix"`
		EmbeddingLLMID    string          `json:"embedding_llm_id"`
		GraphWriteEnabled *bool           `json:"graph_write_enabled"`
		GraphConfig       json.RawMessage `json:"graph_config"`
		Confirm           bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "knowledge.update"); err != nil {
		return "", err
	}
	current, err := resolveKnowledge(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	newName := current.Name
	if n := strings.TrimSpace(params.NewName); n != "" {
		newName = n
	}
	desc := current.Description
	if params.Description != nil {
		desc = pgtype.Text{String: *params.Description, Valid: *params.Description != ""}
	}
	slugArg := pgtype.Text{}
	if s := strings.TrimSpace(params.Slug); s != "" {
		slugArg = pgtype.Text{String: slugutil.Normalize(s, "knowledge"), Valid: true}
	}

	if current.SourceType == "graph" {
		writeEnabled := current.GraphWriteEnabled
		if params.GraphWriteEnabled != nil {
			writeEnabled = *params.GraphWriteEnabled
		}
		graphConfig := current.GraphConfig
		if len(params.GraphConfig) > 0 && string(params.GraphConfig) != "null" {
			graphConfig = params.GraphConfig
		}
		k, err := queries.UpdateGraphKnowledgeSettings(ctx, db.UpdateGraphKnowledgeSettingsParams{
			ID: current.ID, Name: newName, Slug: slugArg, Description: desc,
			GraphWriteEnabled: writeEnabled, GraphConfig: graphConfig,
		})
		if err != nil {
			return "", fmt.Errorf("update knowledge: %w", err)
		}
		audit.Record(ctx, queries, audit.Event{
			Action: "update", ResourceType: "knowledge",
			ResourceID: k.ID.String(), ResourceName: k.Name,
			Summary: "updated graph knowledge via platform assistant",
		})
		return encodeJSON(map[string]interface{}{"updated": true, "knowledge": knowledgeSummary(ctx, queries, k)})
	}

	embeddingLLMID := current.EmbeddingLLMID
	if trimmed := strings.TrimSpace(params.EmbeddingLLMID); trimmed != "" {
		newID, perr := uuid.Parse(trimmed)
		if perr != nil {
			return "", fmt.Errorf("embedding_llm_id must be a UUID")
		}
		if err := embedding.ValidateEmbeddingLLMID(ctx, queries, newID); err != nil {
			return "", err
		}
		embeddingLLMID = uuid.NullUUID{UUID: newID, Valid: true}
	}

	syncSchedule := current.SyncSchedule
	if params.SyncSchedule != nil &&
		(current.SourceType == "s3" || current.SourceType == "drive" ||
			current.SourceType == "git" || current.SourceType == "web") {
		trimmed := strings.TrimSpace(*params.SyncSchedule)
		if err := knowledgesvc.ValidateSyncScheduleAgainstLastIndex(trimmed, current.LastIndexDurationSecs); err != nil {
			return "", err
		}
		syncSchedule = pgtype.Text{String: trimmed, Valid: trimmed != ""}
	}

	s3Prefix := current.S3Prefix
	s3Bucket := current.S3Bucket
	if current.SourceType == "s3" {
		if params.S3Prefix != nil {
			norm := knowledgesvc.NormalizePrefix(*params.S3Prefix)
			s3Prefix = pgtype.Text{String: strings.Trim(norm, "/"), Valid: norm != ""}
		}
		if params.S3Bucket != nil {
			b := strings.TrimSpace(*params.S3Bucket)
			s3Bucket = pgtype.Text{String: b, Valid: b != ""}
		}
	}

	k, err := queries.UpdateKnowledgeCollection(ctx, db.UpdateKnowledgeCollectionParams{
		ID:                      current.ID,
		Name:                    newName,
		Slug:                    slugArg,
		Description:             desc,
		SourceType:              current.SourceType,
		S3Prefix:                s3Prefix,
		S3Bucket:                s3Bucket,
		EmbeddingLLMID:          embeddingLLMID,
		DriveFolderID:           current.DriveFolderID,
		GitPathPrefix:           current.GitPathPrefix,
		GitBranch:               current.GitBranch,
		Microsoft365FolderPath:  current.Microsoft365FolderPath,
		Microsoft365FilePattern: pgtype.Text{String: current.Microsoft365FilePattern, Valid: current.Microsoft365FilePattern != ""},
		Microsoft365Recursive:   pgtype.Bool{Bool: current.Microsoft365Recursive, Valid: true},
		ExtractionMode:          pgtype.Text{Valid: false},
		ExtractionOcrMode:       pgtype.Text{Valid: false},
		DiscoveryProfile:        pgtype.Text{Valid: false},
	})
	if err != nil {
		return "", fmt.Errorf("update knowledge: %w", err)
	}
	if params.SyncSchedule != nil {
		next := knowledgesvc.ComputeNextSyncAt(syncSchedule.String)
		k, err = queries.UpdateKnowledgeSyncSchedule(ctx, db.UpdateKnowledgeSyncScheduleParams{
			ID: k.ID, SyncSchedule: syncSchedule, NextSyncAt: next,
		})
		if err != nil {
			return "", fmt.Errorf("update sync schedule: %w", err)
		}
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "knowledge",
		ResourceID: k.ID.String(), ResourceName: k.Name,
		Summary: "updated knowledge via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "knowledge": knowledgeSummary(ctx, queries, k)})
}

func actionDeleteKnowledge(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "knowledge.delete"); err != nil {
		return "", err
	}
	k, err := resolveKnowledge(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	storageKey, err := queries.DeleteKnowledge(ctx, k.ID)
	if err != nil {
		return "", fmt.Errorf("delete knowledge: %w", err)
	}
	if storageKey.Valid && storageKey.String != "" {
		_ = storage.Default().Delete(ctx, storageKey.String)
	}
	docs, _ := queries.ListKnowledgeDocuments(ctx, k.ID)
	for _, d := range docs {
		if d.StorageKey.Valid && d.StorageKey.String != "" {
			_ = storage.Default().Delete(ctx, d.StorageKey.String)
		}
	}
	_ = storage.DeletePrefix(ctx, storage.Default(), storage.PrefixKnowledge+"/"+k.ID.String())
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "knowledge",
		ResourceID: k.ID.String(), ResourceName: k.Name,
		Summary: "deleted knowledge via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"deleted": true, "id": k.ID.String(), "name": k.Name})
}

func actionSyncKnowledge(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "knowledge.sync"); err != nil {
		return "", err
	}
	k, err := resolveKnowledge(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	trigger := "platform_assistant"
	switch k.SourceType {
	case "s3":
		err = knowledgesvc.EnqueueKnowledgeS3Sync(ctx, queries, k.ID, trigger)
	case "drive":
		err = knowledgesvc.EnqueueKnowledgeDriveSync(ctx, queries, k.ID, trigger)
	case "git":
		err = knowledgesvc.EnqueueKnowledgeGitSync(ctx, queries, k.ID, trigger)
	case "web":
		err = knowledgesvc.EnqueueKnowledgeWebSync(ctx, queries, k.ID, trigger)
	case "rss":
		err = knowledgesvc.EnqueueKnowledgeRSSSync(ctx, queries, k.ID, trigger)
	case "microsoft365":
		err = knowledgesvc.EnqueueKnowledgeMicrosoft365Sync(ctx, queries, k.ID, trigger)
	case "azure_blob":
		err = knowledgesvc.EnqueueKnowledgeAzureBlobSync(ctx, queries, k.ID, trigger)
	case "sftp":
		err = knowledgesvc.EnqueueKnowledgeSFTPSync(ctx, queries, k.ID, trigger)
	default:
		return "", fmt.Errorf("source_type %q has no sync (use reindex for files/graph)", k.SourceType)
	}
	if err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "sync", ResourceType: "knowledge",
		ResourceID: k.ID.String(), ResourceName: k.Name,
		Summary: "queued knowledge sync",
	})
	return encodeJSON(map[string]interface{}{
		"queued": true, "knowledgeId": k.ID.String(), "name": k.Name, "sourceType": k.SourceType,
	})
}

func actionListKnowledgeDocuments(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Limit int    `json:"limit"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	k, err := resolveKnowledge(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	docs, err := queries.ListKnowledgeDocuments(ctx, k.ID)
	if err != nil {
		return "", err
	}
	limit := int(clampLimit(params.Limit))
	if len(docs) > limit {
		docs = docs[:limit]
	}
	items := make([]map[string]interface{}, 0, len(docs))
	for _, d := range docs {
		item := map[string]interface{}{
			"id": d.ID.String(), "status": d.Status, "fileName": d.FileName,
		}
		if d.FileSize.Valid {
			item["fileSize"] = d.FileSize.Int64
		}
		if d.ContentType.Valid {
			item["contentType"] = d.ContentType.String
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{
		"knowledgeId": k.ID.String(), "name": k.Name, "count": len(items), "documents": items,
	})
}

func knowledgeSummary(ctx context.Context, queries *db.Queries, k db.GratiaKnowledge) map[string]interface{} {
	out := map[string]interface{}{
		"id": k.ID.String(), "name": k.Name, "slug": k.Slug, "sourceType": k.SourceType, "status": k.Status,
	}
	if k.Description.Valid {
		out["description"] = k.Description.String
	}
	if k.EmbeddingLLMID.Valid {
		out["embeddingLlmId"] = k.EmbeddingLLMID.UUID.String()
	}
	if k.S3Bucket.Valid {
		out["s3Bucket"] = k.S3Bucket.String
	}
	if k.S3Prefix.Valid {
		out["s3Prefix"] = k.S3Prefix.String
	}
	if k.S3ConnectionMode.Valid {
		out["s3ConnectionMode"] = k.S3ConnectionMode.String
	}
	if k.SyncSchedule.Valid && k.SyncSchedule.String != "" {
		out["syncSchedule"] = k.SyncSchedule.String
	}
	if k.NextSyncAt.Valid {
		out["nextSyncAt"] = k.NextSyncAt.Time.UTC().Format(timeRFC3339)
	}
	if k.LastSyncedAt.Valid {
		out["lastSyncedAt"] = k.LastSyncedAt.Time.UTC().Format(timeRFC3339)
	}
	if k.LastError.Valid && k.LastError.String != "" {
		out["lastError"] = truncate(k.LastError.String, 500)
	}
	if k.SourceType == "graph" {
		out["graphWriteEnabled"] = k.GraphWriteEnabled
		if nodes, err := queries.CountGraphNodes(ctx, k.ID); err == nil {
			out["graphNodeCount"] = nodes
		}
		if edges, err := queries.CountGraphEdges(ctx, k.ID); err == nil {
			out["graphEdgeCount"] = edges
		}
	}
	if count, err := queries.CountKnowledgeDocuments(ctx, k.ID); err == nil {
		out["documentCount"] = count
	}
	if stats, err := knowledgesvc.StorageStatsForKnowledgeIDs(ctx, queries, []uuid.UUID{k.ID}); err == nil {
		if s, ok := stats[k.ID]; ok {
			out["storage"] = s
		}
	}
	if k.UpdatedAt.Valid {
		out["updatedAt"] = k.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}
