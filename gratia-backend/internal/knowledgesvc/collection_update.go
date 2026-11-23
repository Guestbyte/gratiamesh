package knowledgesvc

import (
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/discovery"
	"gratia/internal/slugutil"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// CollectionUpdateRequest carries the mutable metadata fields accepted by
// PUT /api/v1/knowledge/{id}. Pointers distinguish "absent" from "empty"
// so apply logic can treat them as no-ops. Defined here (not in handlers)
// so apply helpers stay pure and HTTP-free.
type CollectionUpdateRequest struct {
	Name              string          `json:"name"`
	Slug              string          `json:"slug,omitempty"`
	Description       string          `json:"description,omitempty"`
	EmbeddingLLMID    string          `json:"embedding_llm_id,omitempty"`
	SyncSchedule      *string         `json:"sync_schedule,omitempty"`
	S3Prefix          *string         `json:"s3_prefix,omitempty"`
	S3Bucket          *string         `json:"s3_bucket,omitempty"`
	S3InlineConfig    json.RawMessage `json:"s3_inline_config,omitempty"`
	DriveInlineConfig json.RawMessage `json:"drive_inline_config,omitempty"`
	DriveFolderID     *string         `json:"drive_folder_id,omitempty"`
	GitInlineConfig   json.RawMessage `json:"git_inline_config,omitempty"`
	GitPathPrefix     *string         `json:"git_path_prefix,omitempty"`
	GitBranch         *string         `json:"git_branch,omitempty"`
	WebInlineConfig   json.RawMessage `json:"web_inline_config,omitempty"`
	GraphWriteEnabled *bool           `json:"graph_write_enabled,omitempty"`
	GraphConfig       json.RawMessage `json:"graph_config,omitempty"`
	ExtractionMode    *string         `json:"extraction_mode,omitempty"`
	ExtractionOCRMode *string         `json:"extraction_ocr_mode,omitempty"`
	DiscoveryProfile  *string         `json:"discovery_profile,omitempty"`
}

// CollectionUpdateResult is what BuildSourceFieldUpdates returns: the sqlc
// params to persist plus the flags the handler turns into side effects
// (reindex on embedding change, discovery enqueue, re-extract prompt).
type CollectionUpdateResult struct {
	Params              db.UpdateKnowledgeCollectionParams
	ReextractRequired   bool
	EmbeddingChanged    bool
	ScheduleChanged     bool
	SyncSchedule        pgtype.Text
	DiscoveryProfileArg pgtype.Text
}

// BuildSourceFieldUpdates normalises and merges the mutable source-specific
// fields of a knowledge collection update. Pure: no HTTP, no DB, no side
// effects. Errors carry a user-facing message ready for HTTP translation.
func BuildSourceFieldUpdates(current db.GratiaKnowledge, req CollectionUpdateRequest) (CollectionUpdateResult, error) {
	out := CollectionUpdateResult{}
	out.Params = db.UpdateKnowledgeCollectionParams{
		ID:                current.ID,
		Name:              req.Name,
		Slug:              pgtype.Text{},
		Description:       pgtype.Text{String: req.Description, Valid: req.Description != ""},
		SourceType:        current.SourceType,
		EmbeddingLLMID:    uuid.NullUUID{UUID: current.EmbeddingLLMID.UUID, Valid: current.EmbeddingLLMID.Valid},
		ExtractionMode:    pgtype.Text{Valid: false},
		ExtractionOcrMode: pgtype.Text{Valid: false},
		DiscoveryProfile:  pgtype.Text{Valid: false},
	}

	if s := strings.TrimSpace(req.Slug); s != "" {
		out.Params.Slug = pgtype.Text{String: slugutil.Normalize(s, "knowledge"), Valid: true}
	}

	// embedding_llm_id change → caller triggers synchronous reindex.
	if trimmed := strings.TrimSpace(req.EmbeddingLLMID); trimmed != "" {
		newID, err := uuid.Parse(trimmed)
		if err != nil {
			return CollectionUpdateResult{}, fmt.Errorf("embedding_llm_id must be a UUID")
		}
		if !current.EmbeddingLLMID.Valid || current.EmbeddingLLMID.UUID != newID {
			out.Params.EmbeddingLLMID = uuid.NullUUID{UUID: newID, Valid: true}
			out.EmbeddingChanged = true
		}
	}

	// extraction_mode override (Fase 1). nil → leave the row alone; string
	// value → set; surface ReextractRequired so the UI can prompt for a
	// background re-extraction of existing documents.
	if req.ExtractionMode != nil {
		trimmed := strings.TrimSpace(*req.ExtractionMode)
		switch trimmed {
		case "inherit", "tika", "internal", "auto":
			if trimmed != current.ExtractionMode {
				out.Params.ExtractionMode = pgtype.Text{String: trimmed, Valid: true}
				out.ReextractRequired = trimmed != "inherit"
			}
		default:
			return CollectionUpdateResult{}, fmt.Errorf("extraction_mode must be one of inherit|tika|internal|auto")
		}
	}

	// extraction_ocr_mode override.
	if req.ExtractionOCRMode != nil {
		trimmed := strings.TrimSpace(*req.ExtractionOCRMode)
		switch trimmed {
		case "inherit", "on", "off":
			if trimmed != current.ExtractionOcrMode {
				out.Params.ExtractionOcrMode = pgtype.Text{String: trimmed, Valid: true}
				out.ReextractRequired = true
			}
		default:
			return CollectionUpdateResult{}, fmt.Errorf("extraction_ocr_mode must be one of inherit|on|off")
		}
	}

	// discovery_profile override (normalized by the domain).
	if req.DiscoveryProfile != nil {
		normalized, derr := discovery.NormalizeProfile(*req.DiscoveryProfile)
		if derr != nil {
			return CollectionUpdateResult{}, derr
		}
		if normalized != current.DiscoveryProfile {
			out.Params.DiscoveryProfile = pgtype.Text{String: normalized, Valid: true}
		}
	}

	// sync_schedule override with validation against last index.
	out.SyncSchedule = current.SyncSchedule
	if req.SyncSchedule != nil &&
		(current.SourceType == "s3" || current.SourceType == "drive" ||
			current.SourceType == "git" || current.SourceType == "web") {
		trimmed := strings.TrimSpace(*req.SyncSchedule)
		if err := ValidateSyncScheduleAgainstLastIndex(trimmed, current.LastIndexDurationSecs); err != nil {
			return CollectionUpdateResult{}, err
		}
		if current.SyncSchedule.String != trimmed || current.SyncSchedule.Valid != (trimmed != "") {
			out.ScheduleChanged = true
			out.SyncSchedule = pgtype.Text{String: trimmed, Valid: trimmed != ""}
		}
	}

	// S3 source fields.
	out.Params.S3Prefix = current.S3Prefix
	out.Params.S3Bucket = current.S3Bucket
	if current.SourceType == "s3" {
		mode := ""
		if current.S3ConnectionMode.Valid {
			mode = strings.TrimSpace(current.S3ConnectionMode.String)
		}
		if mode == "" {
			mode = "platform"
		}
		if req.S3Prefix != nil {
			norm := NormalizePrefix(*req.S3Prefix)
			out.Params.S3Prefix = pgtype.Text{String: strings.Trim(norm, "/"), Valid: norm != ""}
		}
		if req.S3Bucket != nil && mode == "platform" {
			b := strings.TrimSpace(*req.S3Bucket)
			out.Params.S3Bucket = pgtype.Text{String: b, Valid: b != ""}
		}
		if mode == "external_inline" && (len(req.S3InlineConfig) > 0 || req.S3Prefix != nil) {
			patchMap := map[string]any{}
			if len(req.S3InlineConfig) > 0 {
				_ = json.Unmarshal(req.S3InlineConfig, &patchMap)
			}
			if req.S3Prefix != nil {
				patchMap["path_prefix"] = strings.TrimSpace(*req.S3Prefix)
			}
			patchBytes, _ := json.Marshal(patchMap)
			opened, oerr := openInline(current.S3InlineConfig, current.S3InlineSecretEnc)
			if oerr != nil {
				return CollectionUpdateResult{}, fmt.Errorf("invalid s3_inline_config")
			}
			merged, err := MergeInlineS3Config(opened, patchBytes)
			if err != nil {
				return CollectionUpdateResult{}, fmt.Errorf("invalid s3_inline_config")
			}
			var cfg storage.InlineS3Config
			if err := json.Unmarshal(merged, &cfg); err != nil {
				return CollectionUpdateResult{}, fmt.Errorf("invalid s3_inline_config")
			}
			if err := ValidateInlineS3ForProbe(cfg); err != nil {
				return CollectionUpdateResult{}, err
			}
			pub, enc, serr := sealInline(merged)
			if serr != nil {
				return CollectionUpdateResult{}, fmt.Errorf("invalid s3_inline_config")
			}
			out.Params.S3InlineConfig = pub
			out.Params.S3InlineSecretEnc = enc
		}
	}

	// Drive source fields.
	out.Params.DriveFolderID = current.DriveFolderID
	if current.SourceType == "drive" {
		if req.DriveFolderID != nil {
			fid := strings.TrimSpace(*req.DriveFolderID)
			out.Params.DriveFolderID = pgtype.Text{String: fid, Valid: fid != ""}
		}
		mode := ""
		if current.DriveConnectionMode.Valid {
			mode = strings.TrimSpace(current.DriveConnectionMode.String)
		}
		if mode == "external_inline" && len(req.DriveInlineConfig) > 0 {
			opened, oerr := openInline(current.DriveInlineConfig, current.DriveInlineSecretEnc)
			if oerr != nil {
				return CollectionUpdateResult{}, fmt.Errorf("invalid drive_inline_config")
			}
			merged, err := MergeDriveInlineConfig(opened, req.DriveInlineConfig)
			if err != nil {
				return CollectionUpdateResult{}, err
			}
			if _, err := ParseServiceAccountJSON(merged); err != nil {
				return CollectionUpdateResult{}, err
			}
			pub, enc, serr := sealInline(merged)
			if serr != nil {
				return CollectionUpdateResult{}, serr
			}
			out.Params.DriveInlineConfig = pub
			out.Params.DriveInlineSecretEnc = enc
		}
	}

	// Git source fields.
	out.Params.GitPathPrefix = current.GitPathPrefix
	out.Params.GitBranch = current.GitBranch
	if current.SourceType == "git" {
		if req.GitPathPrefix != nil {
			p := strings.TrimSpace(*req.GitPathPrefix)
			out.Params.GitPathPrefix = pgtype.Text{String: strings.Trim(p, "/"), Valid: p != ""}
		}
		if req.GitBranch != nil {
			b := strings.TrimSpace(*req.GitBranch)
			out.Params.GitBranch = pgtype.Text{String: b, Valid: b != ""}
		}
		mode := ""
		if current.GitConnectionMode.Valid {
			mode = strings.TrimSpace(current.GitConnectionMode.String)
		}
		if mode == "external_inline" && len(req.GitInlineConfig) > 0 {
			opened, oerr := openInline(current.GitInlineConfig, current.GitInlineSecretEnc)
			if oerr != nil {
				return CollectionUpdateResult{}, fmt.Errorf("invalid git_inline_config")
			}
			merged, err := MergeGitInlineConfig(opened, req.GitInlineConfig)
			if err != nil {
				return CollectionUpdateResult{}, fmt.Errorf("invalid git_inline_config")
			}
			pub, enc, serr := sealInline(merged)
			if serr != nil {
				return CollectionUpdateResult{}, fmt.Errorf("invalid git_inline_config")
			}
			out.Params.GitInlineConfig = pub
			out.Params.GitInlineSecretEnc = enc
		}
	}

	// Web source fields.
	if current.SourceType == "web" && len(req.WebInlineConfig) > 0 {
		validated, err := ValidateWebCreateInput(req.WebInlineConfig)
		if err != nil {
			return CollectionUpdateResult{}, err
		}
		pub, enc, serr := sealInline(validated)
		if serr != nil {
			return CollectionUpdateResult{}, serr
		}
		out.Params.WebInlineConfig = pub
		out.Params.WebInlineSecretEnc = enc
	}

	return out, nil
}
