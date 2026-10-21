package configbundle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/slugutil"
	"gratia/internal/toolgroups"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Strategy controls how ApplyImport treats existing resources.
type Strategy string

const (
	StrategyMerge          Strategy = "merge"
	StrategyFailOnConflict Strategy = "fail_on_conflict"
)

// ErrImportConflict is returned when strategy=fail_on_conflict and updates would occur.
var ErrImportConflict = errors.New("import conflict: resources already exist")

// ErrImportPrecondition is returned when If-Unmodified-Since is stale.
var ErrImportPrecondition = errors.New("import precondition failed: configuration changed since watermark")

// ImportOptions controls ApplyImport.
type ImportOptions struct {
	DryRun            bool
	SecretsMode       SecretsMode
	Replacements      []Replacement
	Passphrase        string // only for ParseArtifact when encrypted
	GratiaVersion     string
	Strategy          Strategy
	IfUnmodifiedSince *time.Time // optional; max config watermark must be <= this
}

// ImportResult is the outcome of ApplyImport.
type ImportResult struct {
	Plan    *ImportPlan `json:"plan"`
	Applied bool        `json:"applied"`
}

// RunImport parses artifact, applies replacements, builds plan, and optionally applies.
func RunImport(ctx context.Context, q *db.Queries, artifact []byte, opts ImportOptions) (*ImportResult, error) {
	if q == nil {
		return nil, fmt.Errorf("configbundle: nil queries")
	}
	if err := ValidateReplacements(opts.Replacements); err != nil {
		return nil, err
	}
	strategy := opts.Strategy
	if strategy == "" {
		strategy = StrategyMerge
	}
	if strategy != StrategyMerge && strategy != StrategyFailOnConflict {
		return nil, fmt.Errorf("configbundle: unsupported strategy %q", strategy)
	}
	b, err := ParseArtifact(artifact, opts.Passphrase)
	if err != nil {
		return nil, err
	}
	mode := opts.SecretsMode
	if mode == "" {
		mode = b.Manifest.SecretsMode
	}
	if mode == "" {
		mode = SecretsOmit
	}
	inv := BundleToInventory(b)
	hits := ApplyReplacements(&inv, opts.Replacements)
	plan, err := BuildPlan(ctx, q, inv, mode)
	if err != nil {
		return nil, err
	}
	plan.ReplacementHits = hits
	out := &ImportResult{Plan: plan}

	var watermark time.Time
	if opts.IfUnmodifiedSince != nil {
		wm, werr := ConfigWatermark(ctx, q)
		if werr != nil {
			return out, werr
		}
		watermark = wm
	}
	if err := CheckImportGuards(plan, opts, watermark); err != nil {
		return out, err
	}

	if opts.DryRun {
		return out, nil
	}
	if err := ApplyImport(ctx, q, inv, mode); err != nil {
		return out, err
	}
	out.Applied = true
	return out, nil
}

// CheckImportGuards enforces fail_on_conflict and If-Unmodified-Since.
// watermark is ignored unless opts.IfUnmodifiedSince is set.
func CheckImportGuards(plan *ImportPlan, opts ImportOptions, watermark time.Time) error {
	strategy := opts.Strategy
	if strategy == "" {
		strategy = StrategyMerge
	}
	if opts.IfUnmodifiedSince != nil {
		if watermark.After(opts.IfUnmodifiedSince.UTC()) {
			return fmt.Errorf("%w (watermark %s > %s)", ErrImportPrecondition,
				watermark.UTC().Format(time.RFC3339), opts.IfUnmodifiedSince.UTC().Format(time.RFC3339))
		}
	}
	if strategy == StrategyFailOnConflict && plan != nil && len(plan.Update) > 0 {
		return fmt.Errorf("%w (%d existing resources)", ErrImportConflict, len(plan.Update))
	}
	return nil
}

// ApplyImport upserts inventory into the database (merge strategy).
func ApplyImport(ctx context.Context, q *db.Queries, inv Inventory, mode SecretsMode) error {
	if err := applyLLMs(ctx, q, inv.LLMs, mode); err != nil {
		return err
	}
	if err := applyToolGroups(ctx, q, inv.ToolGroups); err != nil {
		return err
	}
	if err := applyTools(ctx, q, inv.Tools, mode); err != nil {
		return err
	}
	if err := applyMCP(ctx, q, inv.MCPServers, mode); err != nil {
		return err
	}
	if err := applyDatasources(ctx, q, inv.Datasources, mode); err != nil {
		return err
	}
	if err := applyKnowledge(ctx, q, inv.Knowledge, mode); err != nil {
		return err
	}
	if err := applyDataRetrievers(ctx, q, inv.DataRetrievers); err != nil {
		return err
	}
	if err := applySandboxes(ctx, q, inv.Sandboxes); err != nil {
		return err
	}
	if err := applyAgents(ctx, q, inv.Agents); err != nil {
		return err
	}
	if err := applyDataAgents(ctx, q, inv.DataAgents, mode); err != nil {
		return err
	}
	if inv.AppSettings != nil {
		if err := applyAppSettings(ctx, q, inv.AppSettings); err != nil {
			return err
		}
	}
	return nil
}

func textOrNull(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func mapJSON(m map[string]interface{}) []byte {
	if m == nil {
		return []byte("{}")
	}
	b, err := json.Marshal(m)
	if err != nil {
		return []byte("{}")
	}
	return b
}

func applyLLMs(ctx context.Context, q *db.Queries, defs []LLMDef, mode SecretsMode) error {
	for _, d := range defs {
		extra := mapJSON(d.Extra)
		quota := mapJSON(d.TokenQuota)
		// Since migration 00094 llms carry no secrets: d.APIKey (legacy
		// bundles) is ignored; the provider credential owns the key.
		params := db.CreateLLMParams{
			Name:            d.Name,
			Provider:        d.Provider,
			ModelName:       d.ModelName,
			BaseURL:         textOrNull(d.BaseURL),
			Enabled:         d.Enabled,
			Extra:           extra,
			TokenQuota:      quota,
			ReasoningEffort: textOrNull(d.ReasoningEffort),
		}
		if d.MaxInputTokens != nil {
			params.MaxInputTokens = pgtype.Int4{Int32: *d.MaxInputTokens, Valid: true}
		}
		if d.MaxOutputTokens != nil {
			params.MaxOutputTokens = pgtype.Int4{Int32: *d.MaxOutputTokens, Valid: true}
		}
		if d.Temperature != nil {
			params.Temperature = pgtype.Float8{Float64: *d.Temperature, Valid: true}
		}
		existing, err := q.GetLLMByName(ctx, d.Name)
		if err == pgx.ErrNoRows {
			if _, err := q.CreateLLM(ctx, params); err != nil {
				return fmt.Errorf("create llm %s: %w", d.Name, err)
			}
			continue
		}
		if err != nil {
			return err
		}
		up := db.UpdateLLMParams{
			ID:              existing.ID,
			Name:            params.Name,
			Provider:        params.Provider,
			ModelName:       params.ModelName,
			BaseURL:         params.BaseURL,
			Enabled:         params.Enabled,
			MaxInputTokens:  params.MaxInputTokens,
			MaxOutputTokens: params.MaxOutputTokens,
			Temperature:     params.Temperature,
			Extra:           params.Extra,
			TokenQuota:      params.TokenQuota,
			ReasoningEffort: params.ReasoningEffort,
		}
		if _, err := q.UpdateLLM(ctx, up); err != nil {
			return fmt.Errorf("update llm %s: %w", d.Name, err)
		}
	}
	return nil
}

func applyToolGroups(ctx context.Context, q *db.Queries, defs []ToolGroupDef) error {
	for _, d := range defs {
		if d.IsSystem {
			continue // boot-managed
		}
		existing, err := q.GetToolGroupBySlug(ctx, d.Slug)
		if err == pgx.ErrNoRows {
			_, err = q.CreateToolGroup(ctx, db.CreateToolGroupParams{
				Name:        d.Name,
				Slug:        d.Slug,
				Description: textOrNull(d.Description),
			})
			if err != nil {
				return fmt.Errorf("create tool_group %s: %w", d.Slug, err)
			}
			continue
		}
		if err != nil {
			return err
		}
		_, err = q.UpdateToolGroup(ctx, db.UpdateToolGroupParams{
			ID:          existing.ID,
			Name:        d.Name,
			Description: textOrNull(d.Description),
		})
		if err != nil {
			return fmt.Errorf("update tool_group %s: %w", d.Slug, err)
		}
	}
	return nil
}

func applyTools(ctx context.Context, q *db.Queries, defs []ToolDef, mode SecretsMode) error {
	for _, d := range defs {
		if d.ToolType == "platform" || len(d.Name) >= 3 && d.Name[:3] == "gm_" {
			continue
		}
		groupID := toolgroups.UngroupedID
		if d.Group != "" {
			if g, err := q.GetToolGroupBySlug(ctx, d.Group); err == nil {
				groupID = g.ID
			}
		}
		cfg := mapJSON(d.Config)
		if mode == SecretsOmit {
			cfg = datasources.RedactConfigJSON(cfg)
		}
		tags := d.Tags
		if tags == nil {
			tags = []string{}
		}
		existing, err := q.GetToolByName(ctx, d.Name)
		if err == pgx.ErrNoRows {
			_, err = q.CreateTool(ctx, db.CreateToolParams{
				Name: d.Name, ToolType: d.ToolType, Description: textOrNull(d.Description),
				Config: cfg, Enabled: d.Enabled, GroupID: groupID, Tags: tags,
			})
			if err != nil {
				return fmt.Errorf("create tool %s: %w", d.Name, err)
			}
			continue
		}
		if err != nil {
			return err
		}
		if mode == SecretsOmit {
			merged, merr := datasources.MergeSecrets(cfg, existing.Config)
			if merr == nil {
				cfg = merged
			} else {
				cfg = existing.Config
			}
		}
		_, err = q.UpdateTool(ctx, db.UpdateToolParams{
			ID: existing.ID, Name: d.Name, ToolType: d.ToolType, Description: textOrNull(d.Description),
			Config: cfg, Enabled: d.Enabled, GroupID: groupID, Tags: tags,
		})
		if err != nil {
			return fmt.Errorf("update tool %s: %w", d.Name, err)
		}
	}
	return nil
}

func applyMCP(ctx context.Context, q *db.Queries, defs []MCPServerDef, mode SecretsMode) error {
	for _, d := range defs {
		cfg := mapJSON(d.Config)
		existing, err := q.GetMCPServerByName(ctx, d.Name)
		if err == pgx.ErrNoRows {
			_, err = q.CreateMCPServer(ctx, db.CreateMCPServerParams{
				Name: d.Name, URL: d.URL, Enabled: d.Enabled, Config: cfg,
			})
			if err != nil {
				return fmt.Errorf("create mcp %s: %w", d.Name, err)
			}
			continue
		}
		if err != nil {
			return err
		}
		if mode == SecretsOmit {
			merged, merr := datasources.MergeSecrets(cfg, existing.Config)
			if merr == nil {
				cfg = merged
			} else {
				cfg = existing.Config
			}
		}
		_, err = q.UpdateMCPServer(ctx, db.UpdateMCPServerParams{
			ID: existing.ID, Name: d.Name, URL: d.URL, Enabled: d.Enabled, Config: cfg,
		})
		if err != nil {
			return fmt.Errorf("update mcp %s: %w", d.Name, err)
		}
	}
	return nil
}

func applyDatasources(ctx context.Context, q *db.Queries, defs []DatasourceDef, mode SecretsMode) error {
	for _, d := range defs {
		cfg := mapJSON(d.Config)
		row, found, err := resolveDatasource(ctx, q, d.Slug, d.Name)
		if err != nil {
			return err
		}
		if !found {
			slug := strings.TrimSpace(d.Slug)
			if slug == "" {
				slug = slugutil.FromName(d.Name, "datasource")
			} else {
				slug = slugutil.Normalize(slug, "datasource")
			}
			pub, enc, serr := datasources.SaveStoredConfig(cfg)
			if serr != nil {
				return fmt.Errorf("seal datasource %s: %w", d.Name, serr)
			}
			_, err = q.CreateDatasource(ctx, db.CreateDatasourceParams{
				Name: d.Name, Slug: slug, Kind: d.Kind, Config: pub, Status: "unknown", ConfigSecretEnc: enc,
			})
			if err != nil {
				return fmt.Errorf("create datasource %s: %w", d.Name, err)
			}
			continue
		}
		opened, oerr := datasources.OpenStoredConfig(row.Config, row.ConfigSecretEnc)
		if oerr != nil {
			return fmt.Errorf("open datasource %s: %w", d.Name, oerr)
		}
		if mode == SecretsOmit {
			merged, merr := datasources.MergeSecrets(cfg, opened)
			if merr == nil {
				cfg = merged
			} else {
				cfg = opened
			}
		}
		pub, enc, serr := datasources.SaveStoredConfig(cfg)
		if serr != nil {
			return fmt.Errorf("seal datasource %s: %w", d.Name, serr)
		}
		slug := row.Slug
		if s := strings.TrimSpace(d.Slug); s != "" {
			slug = slugutil.Normalize(s, "datasource")
		}
		_, err = q.UpdateDatasource(ctx, db.UpdateDatasourceParams{
			ID: row.ID, Name: d.Name, Slug: slug, Kind: d.Kind, Config: pub, Status: row.Status, ConfigSecretEnc: enc,
		})
		if err != nil {
			return fmt.Errorf("update datasource %s: %w", d.Name, err)
		}
	}
	return nil
}

func resolveDatasource(ctx context.Context, q *db.Queries, slug, name string) (db.GratiaDatasource, bool, error) {
	if s := strings.TrimSpace(slug); s != "" {
		row, err := q.GetDatasourceBySlug(ctx, s)
		if err == nil {
			return row, true, nil
		}
		if err != pgx.ErrNoRows {
			return db.GratiaDatasource{}, false, err
		}
	}
	row, n, err := firstDatasourceByName(ctx, q, name)
	if err != nil {
		return db.GratiaDatasource{}, false, err
	}
	return row, n > 0, nil
}

func firstDatasourceByName(ctx context.Context, q *db.Queries, name string) (db.GratiaDatasource, int, error) {
	rows, err := q.ListDatasources(ctx)
	if err != nil {
		return db.GratiaDatasource{}, 0, err
	}
	n := 0
	var first db.GratiaDatasource
	for _, r := range rows {
		if r.Name == name {
			if n == 0 {
				first = r
			}
			n++
		}
	}
	return first, n, nil
}

func applyKnowledge(ctx context.Context, q *db.Queries, defs []KnowledgeDef, mode SecretsMode) error {
	for _, d := range defs {
		var emb uuid.NullUUID
		if d.EmbeddingLLM != "" {
			if llm, err := q.GetLLMByName(ctx, d.EmbeddingLLM); err == nil {
				emb = uuid.NullUUID{UUID: llm.ID, Valid: true}
			}
		}
		var dsID uuid.NullUUID
		if d.DatasourceName != "" {
			if row, ok, err := resolveDatasource(ctx, q, d.DatasourceName, d.DatasourceName); err == nil && ok {
				dsID = uuid.NullUUID{UUID: row.ID, Valid: true}
			}
		}
		s3cfg := mapJSON(d.S3InlineConfig)
		drive := mapJSON(d.DriveInlineConfig)
		git := mapJSON(d.GitInlineConfig)
		web := mapJSON(d.WebInlineConfig)
		m365 := mapJSON(d.Microsoft365InlineConfig)
		existing, found, err := resolveKnowledge(ctx, q, d.Slug, d.Name)
		if err != nil {
			return err
		}
		if !found {
			slug := strings.TrimSpace(d.Slug)
			if slug == "" {
				slug = slugutil.FromName(d.Name, "knowledge")
			} else {
				slug = slugutil.Normalize(slug, "knowledge")
			}
			_, err = q.CreateKnowledgeCollection(ctx, db.CreateKnowledgeCollectionParams{
				Name: d.Name, Slug: slug, Description: textOrNull(d.Description), SourceType: d.SourceType,
				S3Prefix: textOrNull(d.S3Prefix), S3Bucket: textOrNull(d.S3Bucket),
				EmbeddingLLMID: emb, S3ConnectionMode: textOrNull(d.S3ConnectionMode),
				DatasourceID: dsID, S3InlineConfig: s3cfg, SyncSchedule: textOrNull(d.SyncSchedule),
				DriveConnectionMode: textOrNull(d.DriveConnectionMode), DriveInlineConfig: drive,
				DriveFolderID: textOrNull(d.DriveFolderID), GitConnectionMode: textOrNull(d.GitConnectionMode),
				GitInlineConfig: git, GitPathPrefix: textOrNull(d.GitPathPrefix), GitBranch: textOrNull(d.GitBranch),
				WebInlineConfig: web, Microsoft365ConnectionMode: textOrNull(d.Microsoft365ConnectionMode),
				Microsoft365InlineConfig: m365, Microsoft365FolderPath: textOrNull(d.Microsoft365FolderPath),
				Microsoft365FilePattern: d.Microsoft365FilePattern, Microsoft365Recursive: d.Microsoft365Recursive,
				ExtractionMode: d.ExtractionMode, DiscoveryProfile: d.DiscoveryProfile,
			})
			if err != nil {
				return fmt.Errorf("create knowledge %s: %w", d.Name, err)
			}
			continue
		}
		if mode == SecretsOmit {
			s3cfg, _ = datasources.MergeSecrets(s3cfg, existing.S3InlineConfig)
			drive, _ = datasources.MergeSecrets(drive, existing.DriveInlineConfig)
			git, _ = datasources.MergeSecrets(git, existing.GitInlineConfig)
			web, _ = datasources.MergeSecrets(web, existing.WebInlineConfig)
			m365, _ = datasources.MergeSecrets(m365, existing.Microsoft365InlineConfig)
		}
		slugArg := pgtype.Text{}
		if s := strings.TrimSpace(d.Slug); s != "" {
			slugArg = pgtype.Text{String: slugutil.Normalize(s, "knowledge"), Valid: true}
		}
		_, err = q.UpdateKnowledgeCollection(ctx, db.UpdateKnowledgeCollectionParams{
			ID: existing.ID, Name: d.Name, Slug: slugArg, Description: textOrNull(d.Description), SourceType: d.SourceType,
			S3Prefix: textOrNull(d.S3Prefix), S3Bucket: textOrNull(d.S3Bucket), EmbeddingLLMID: emb,
			S3InlineConfig: s3cfg, DriveInlineConfig: drive, DriveFolderID: textOrNull(d.DriveFolderID),
			GitInlineConfig: git, GitPathPrefix: textOrNull(d.GitPathPrefix), GitBranch: textOrNull(d.GitBranch),
			WebInlineConfig: web, Microsoft365InlineConfig: m365,
			Microsoft365FolderPath:  textOrNull(d.Microsoft365FolderPath),
			Microsoft365FilePattern: textOrNull(d.Microsoft365FilePattern),
			Microsoft365Recursive:   pgtype.Bool{Bool: d.Microsoft365Recursive, Valid: true},
			ExtractionMode:          textOrNull(d.ExtractionMode), ExtractionOcrMode: textOrNull(d.ExtractionOcrMode),
			DiscoveryProfile: textOrNull(d.DiscoveryProfile),
		})
		if err != nil {
			return fmt.Errorf("update knowledge %s: %w", d.Name, err)
		}
	}
	return nil
}

func resolveKnowledge(ctx context.Context, q *db.Queries, slug, name string) (db.GratiaKnowledge, bool, error) {
	if s := strings.TrimSpace(slug); s != "" {
		row, err := q.GetKnowledgeBySlug(ctx, s)
		if err == nil {
			return row, true, nil
		}
		if err != pgx.ErrNoRows {
			return db.GratiaKnowledge{}, false, err
		}
	}
	row, n, err := firstKnowledgeByName(ctx, q, name)
	if err != nil {
		return db.GratiaKnowledge{}, false, err
	}
	return row, n > 0, nil
}

func firstKnowledgeByName(ctx context.Context, q *db.Queries, name string) (db.GratiaKnowledge, int, error) {
	n := 0
	var first db.GratiaKnowledge
	offset := int32(0)
	for {
		rows, err := q.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: 500, Offset: offset})
		if err != nil {
			return db.GratiaKnowledge{}, 0, err
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			if r.Name == name {
				if n == 0 {
					first = r
				}
				n++
			}
		}
		if int32(len(rows)) < 500 {
			break
		}
		offset += 500
	}
	return first, n, nil
}

func applyDataRetrievers(ctx context.Context, q *db.Queries, defs []DataRetrieverDef) error {
	for _, d := range defs {
		ds, ok, err := resolveDatasource(ctx, q, d.Datasource, d.Datasource)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("data_retriever %s: datasource %q not found", d.Name, d.Datasource)
		}
		kb, kok, err := resolveKnowledge(ctx, q, d.Knowledge, d.Knowledge)
		if err != nil {
			return err
		}
		if !kok {
			return fmt.Errorf("data_retriever %s: knowledge %q not found", d.Name, d.Knowledge)
		}
		cols, _ := json.Marshal(d.ContentColumns)
		if d.ContentColumns == nil {
			cols = []byte("[]")
		}
		existing, found, err := firstDataRetrieverByName(ctx, q, d.Name)
		if err != nil {
			return err
		}
		if !found {
			_, err = q.CreateDataRetriever(ctx, db.CreateDataRetrieverParams{
				Name: d.Name, Type: d.Type, DatasourceID: ds.ID, KnowledgeID: kb.ID,
				ContentColumns: cols, Incremental: d.Incremental, Enabled: d.Enabled,
				SQLQuery: textOrNull(d.SQLQuery), IncrementalSQLQuery: textOrNull(d.IncrementalSQLQuery),
				FolderPath: textOrNull(d.FolderPath), FilePattern: textOrNull(d.FilePattern),
				Recursive: d.Recursive, CronExpression: textOrNull(d.CronExpression),
			})
			if err != nil {
				return fmt.Errorf("create data_retriever %s: %w", d.Name, err)
			}
			continue
		}
		_, err = q.UpdateDataRetriever(ctx, db.UpdateDataRetrieverParams{
			ID: existing.ID, Name: d.Name, Type: d.Type, DatasourceID: ds.ID, KnowledgeID: kb.ID,
			ContentColumns: cols, Incremental: d.Incremental, Enabled: d.Enabled,
			SQLQuery: textOrNull(d.SQLQuery), IncrementalSQLQuery: textOrNull(d.IncrementalSQLQuery),
			FolderPath: textOrNull(d.FolderPath), FilePattern: textOrNull(d.FilePattern),
			Recursive: d.Recursive, CronExpression: textOrNull(d.CronExpression),
		})
		if err != nil {
			return fmt.Errorf("update data_retriever %s: %w", d.Name, err)
		}
	}
	return nil
}

func firstDataRetrieverByName(ctx context.Context, q *db.Queries, name string) (db.GratiaDataRetriever, bool, error) {
	rows, err := q.ListDataRetrievers(ctx)
	if err != nil {
		return db.GratiaDataRetriever{}, false, err
	}
	for _, r := range rows {
		if r.Name == name {
			return r, true, nil
		}
	}
	return db.GratiaDataRetriever{}, false, nil
}

func applySandboxes(ctx context.Context, q *db.Queries, defs []SandboxDef) error {
	for _, d := range defs {
		var mcpID uuid.NullUUID
		if d.MCPServerName != "" {
			if m, err := q.GetMCPServerByName(ctx, d.MCPServerName); err == nil {
				mcpID = uuid.NullUUID{UUID: m.ID, Valid: true}
			}
		}
		cfg := mapJSON(d.Config)
		existing, err := q.GetSandboxByName(ctx, d.Name)
		var sb db.GratiaSandbox
		if err == pgx.ErrNoRows {
			sb, err = q.CreateSandbox(ctx, db.CreateSandboxParams{
				Name: d.Name, RuntimeLanguage: d.RuntimeLanguage, Status: "stopped",
				MCPServerID: mcpID, Config: cfg,
			})
			if err != nil {
				return fmt.Errorf("create sandbox %s: %w", d.Name, err)
			}
		} else if err != nil {
			return err
		} else {
			sb = existing
			_, err = q.UpdateSandbox(ctx, db.UpdateSandboxParams{
				ID: existing.ID, Name: existing.Name, RuntimeLanguage: d.RuntimeLanguage, Status: existing.Status,
				MCPServerID: mcpID, InternalBaseURL: existing.InternalBaseURL, Config: cfg,
			})
			if err != nil {
				return fmt.Errorf("update sandbox %s: %w", d.Name, err)
			}
		}
		for _, c := range d.Commands {
			_, err := q.GetSandboxCommandByName(ctx, db.GetSandboxCommandByNameParams{SandboxID: sb.ID, Name: c.Name})
			inSch := mapJSON(c.InputSchema)
			outSch := mapJSON(c.OutputSchema)
			if err == pgx.ErrNoRows {
				_, err = q.CreateSandboxCommand(ctx, db.CreateSandboxCommandParams{
					SandboxID: sb.ID, Name: c.Name, Description: textOrNull(c.Description),
					InputSchema: inSch, OutputSchema: outSch, SourceCode: c.SourceCode,
					SourceLanguage: c.SourceLanguage, Version: 1, Enabled: c.Enabled,
					ExecutionTimeoutSec: c.ExecutionTimeoutSec,
				})
				if err != nil {
					return fmt.Errorf("create sandbox cmd %s/%s: %w", d.Name, c.Name, err)
				}
				continue
			}
			if err != nil {
				return err
			}
			// Update via UpdateSandboxCommand if available
			if uerr := updateSandboxCommandBestEffort(ctx, q, sb.ID, c); uerr != nil {
				return uerr
			}
		}
	}
	return nil
}

func updateSandboxCommandBestEffort(ctx context.Context, q *db.Queries, sandboxID uuid.UUID, c SandboxCommandDef) error {
	cmd, err := q.GetSandboxCommandByName(ctx, db.GetSandboxCommandByNameParams{SandboxID: sandboxID, Name: c.Name})
	if err != nil {
		return err
	}
	_, err = q.UpdateSandboxCommand(ctx, db.UpdateSandboxCommandParams{
		ID: cmd.ID, Name: c.Name, Description: textOrNull(c.Description),
		InputSchema: mapJSON(c.InputSchema), OutputSchema: mapJSON(c.OutputSchema),
		SourceCode: c.SourceCode, SourceLanguage: c.SourceLanguage, Enabled: c.Enabled,
		ExecutionTimeoutSec: c.ExecutionTimeoutSec, SourceVersions: cmd.SourceVersions,
	})
	if err != nil {
		return fmt.Errorf("update sandbox cmd %s: %w", c.Name, err)
	}
	return nil
}

func applyAgents(ctx context.Context, q *db.Queries, defs []AgentDef) error {
	for _, d := range defs {
		var llmID uuid.NullUUID
		if d.LLMName != "" {
			if llm, err := q.GetLLMByName(ctx, d.LLMName); err == nil {
				llmID = uuid.NullUUID{UUID: llm.ID, Valid: true}
			}
		}
		var kids []uuid.UUID
		for _, kn := range d.Knowledge {
			if row, n, err := firstKnowledgeByName(ctx, q, kn); err == nil && n > 0 {
				kids = append(kids, row.ID)
			}
		}
		if kids == nil {
			kids = []uuid.UUID{}
		}
		mem := d.ChatMemoryLimit
		if mem == 0 {
			mem = 20
		}
		params := db.CreateAgentParams{
			Indicator: d.Indicator, Name: d.Name, AgentType: d.AgentType, LLMID: llmID,
			Description: textOrNull(d.Description), SystemPrompt: textOrNull(d.SystemPrompt),
			Enabled: d.Enabled, KnowledgeIds: kids, ChatMemoryLimit: mem,
			OrchestrationConfig: mapJSON(d.OrchestrationConfig), TokenQuota: mapJSON(d.TokenQuota),
			RunBudget: mapJSON(d.RunBudget), RequireRagCitation: d.RequireRagCitation,
			ReasoningEffort: textOrNull(d.ReasoningEffort), ContextPolicy: mapJSON(d.ContextPolicy),
		}
		if d.Temperature != nil {
			params.Temperature = pgtype.Float8{Float64: *d.Temperature, Valid: true}
		}
		existing, err := q.GetAgentByIndicator(ctx, d.Indicator)
		var agent db.GratiaAgent
		if err == pgx.ErrNoRows {
			agent, err = q.CreateAgent(ctx, params)
			if err != nil {
				return fmt.Errorf("create agent %s: %w", d.Indicator, err)
			}
		} else if err != nil {
			return err
		} else {
			agent = existing
			_, err = q.UpdateAgent(ctx, db.UpdateAgentParams{
				ID: existing.ID, Name: params.Name, AgentType: params.AgentType, LLMID: params.LLMID,
				Description: params.Description, SystemPrompt: params.SystemPrompt, Temperature: params.Temperature,
				Enabled: params.Enabled, AvatarURL: existing.AvatarURL, KnowledgeIds: params.KnowledgeIds,
				ChatMemoryLimit: params.ChatMemoryLimit, OrchestrationConfig: params.OrchestrationConfig,
				TokenQuota: params.TokenQuota, RunBudget: params.RunBudget,
				RequireRagCitation: pgtype.Bool{Bool: params.RequireRagCitation, Valid: true},
				ReasoningEffort:    params.ReasoningEffort,
				ContextPolicy:      params.ContextPolicy,
			})
			if err != nil {
				return fmt.Errorf("update agent %s: %w", d.Indicator, err)
			}
		}
		_ = q.ClearAgentTools(ctx, agent.ID)
		for _, tn := range d.Tools {
			if t, err := q.GetToolByName(ctx, tn); err == nil {
				_ = q.AddAgentTool(ctx, db.AddAgentToolParams{AgentID: agent.ID, ToolID: t.ID})
			}
		}
		_ = q.ClearAgentToolGroups(ctx, agent.ID)
		for _, gs := range d.ToolGroups {
			if g, err := q.GetToolGroupBySlug(ctx, gs); err == nil {
				_ = q.AddAgentToolGroup(ctx, db.AddAgentToolGroupParams{AgentID: agent.ID, GroupID: g.ID})
			}
		}
	}
	return nil
}

func applyDataAgents(ctx context.Context, q *db.Queries, defs []DataAgentDef, mode SecretsMode) error {
	for _, d := range defs {
		llm, err := q.GetLLMByName(ctx, d.LLMName)
		if err != nil {
			return fmt.Errorf("data_agent %s: llm %q: %w", d.Indicator, d.LLMName, err)
		}
		cfg := mapJSON(d.SourceConfig)
		val := mapJSON(d.SQLValidatorConfig)
		existing, err := q.GetDataAgentByIndicator(ctx, d.Indicator)
		if err == pgx.ErrNoRows {
			_, err = q.CreateDataAgent(ctx, db.CreateDataAgentParams{
				Name: d.Name, Indicator: d.Indicator, Description: textOrNull(d.Description),
				SourceType: d.SourceType, SourceConfig: cfg, LLMID: llm.ID,
				SQLValidatorConfig: val, Enabled: d.Enabled,
			})
			if err != nil {
				return fmt.Errorf("create data_agent %s: %w", d.Indicator, err)
			}
			continue
		}
		if err != nil {
			return err
		}
		if mode == SecretsOmit {
			merged, merr := datasources.MergeSecrets(cfg, existing.SourceConfig)
			if merr == nil {
				cfg = merged
			} else {
				cfg = existing.SourceConfig
			}
		}
		_, err = q.UpdateDataAgent(ctx, db.UpdateDataAgentParams{
			ID: existing.ID, Name: d.Name, Description: textOrNull(d.Description),
			SourceType: d.SourceType, SourceConfig: cfg, LLMID: llm.ID,
			SQLValidatorConfig: val, Enabled: d.Enabled,
		})
		if err != nil {
			return fmt.Errorf("update data_agent %s: %w", d.Indicator, err)
		}
	}
	return nil
}

func applyAppSettings(ctx context.Context, q *db.Queries, def *AppSettingsDef) error {
	row, err := q.GetAppSettings(ctx)
	if err != nil {
		return fmt.Errorf("app_settings: %w", err)
	}
	params := db.UpdateAppSettingsParams{
		CurrentEmbeddingModel:     textOrNull(def.CurrentEmbeddingModel),
		PendingEmbeddingModel:     row.PendingEmbeddingModel,
		LogLevel:                  def.LogLevel,
		MaxConcurrentUpstream:     def.MaxConcurrentUpstream,
		DefaultChunkSize:          def.DefaultChunkSize,
		DefaultChunkOverlap:       def.DefaultChunkOverlap,
		HnswM:                     def.HnswM,
		HnswEfConstruction:        def.HnswEfConstruction,
		HnswEfSearch:              def.HnswEfSearch,
		RateLimitEnabled:          def.RateLimitEnabled,
		RateLimitPerMinute:        def.RateLimitPerMinute,
		BrandingName:              textOrNull(def.BrandingName),
		BrandingLogoURL:           textOrNull(def.BrandingLogoURL),
		LLMProviderDefaults:       mapJSON(def.LLMProviderDefaults),
		DashboardStatsHours:       def.DashboardStatsHours,
		KnowledgeS3MaxObjects:     def.KnowledgeS3MaxObjects,
		KnowledgeS3MaxEnqueue:     def.KnowledgeS3MaxEnqueue,
		KnowledgeS3EnqueueBatch:   def.KnowledgeS3EnqueueBatch,
		KnowledgeIngestMaxPending: def.KnowledgeIngestMaxPending,
		DefaultUserTokenQuota:     mapJSON(def.DefaultUserTokenQuota),
		DefaultAgentTokenQuota:    mapJSON(def.DefaultAgentTokenQuota),
		DefaultLLMTokenQuota:      mapJSON(def.DefaultLLMTokenQuota),
		TokenQuotaTimezone:        def.TokenQuotaTimezone,
		ExtractionMode:            def.ExtractionMode,
		ExtractionOcrEnabled:      def.ExtractionOcrEnabled,
		ExtractionOcrLLMID:        row.ExtractionOcrLLMID,
		ExtractionOcrConfig:       row.ExtractionOcrConfig,
		ExtractionMaxBytes:        def.ExtractionMaxBytes,
		MaxConcurrentJobs:         def.MaxConcurrentJobs,
		JobRetentionDays:          def.JobRetentionDays,
		AutoscalingConfig:         mapJSON(def.AutoscalingConfig),
		BrandTheme:                mapJSON(def.BrandTheme),
		ShowPoweredBy:             def.ShowPoweredBy,
	}
	if params.LogLevel == "" {
		params.LogLevel = row.LogLevel
	}
	if params.TokenQuotaTimezone == "" {
		params.TokenQuotaTimezone = row.TokenQuotaTimezone
	}
	if params.ExtractionMode == "" {
		params.ExtractionMode = row.ExtractionMode
	}
	_, err = q.UpdateAppSettings(ctx, params)
	if err != nil {
		return err
	}
	if def.SetupCompletedAt == "" && def.SetupIntent == nil {
		return nil
	}
	completed := row.SetupCompletedAt
	if def.SetupCompletedAt != "" {
		if t, terr := time.Parse(time.RFC3339, def.SetupCompletedAt); terr == nil {
			completed = pgtype.Timestamptz{Time: t, Valid: true}
		} else {
			completed = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
		}
	}
	intent := row.SetupIntent
	if def.SetupIntent != nil {
		intent = mapJSON(def.SetupIntent)
	}
	return q.SaveSetupState(ctx, db.SaveSetupStateParams{
		SetupCompletedAt: completed,
		SetupIntent:      intent,
	})
}
