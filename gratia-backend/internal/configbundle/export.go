package configbundle

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/secretjson"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const listPageSize int32 = 500

// Exporter loads definitions from sqlc Queries into an Inventory.
type Exporter struct {
	Q *db.Queries
}

// LoadInventory reads all exportable definitions from the database.
func (e *Exporter) LoadInventory(ctx context.Context) (Inventory, error) {
	if e == nil || e.Q == nil {
		return Inventory{}, fmt.Errorf("configbundle: nil exporter queries")
	}
	inv := Inventory{}

	if err := e.loadAppSettings(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadLLMs(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadToolGroups(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadTools(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadMCP(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadSandboxes(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadKnowledge(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadDatasources(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadDataRetrievers(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadDataProducts(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadGlossary(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadOAuthClients(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	if err := e.loadAgents(ctx, &inv); err != nil {
		return Inventory{}, err
	}
	return inv, nil
}

// Export builds a scoped bundle from the live database.
// passphrase is required when mode is SecretsEncrypted.
func (e *Exporter) Export(ctx context.Context, scope Scope, mode SecretsMode, gratiaVersion, passphrase string) (*Bundle, []byte, error) {
	inv, err := e.LoadInventory(ctx)
	if err != nil {
		return nil, nil, err
	}
	return SelectAndPack(inv, scope, mode, gratiaVersion, passphrase)
}

func (e *Exporter) loadAppSettings(ctx context.Context, inv *Inventory) error {
	row, err := e.Q.GetAppSettings(ctx)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil
		}
		return fmt.Errorf("configbundle: app_settings: %w", err)
	}
	inv.AppSettings = &AppSettingsDef{
		LogLevel:                  row.LogLevel,
		MaxConcurrentUpstream:     row.MaxConcurrentUpstream,
		DefaultChunkSize:          row.DefaultChunkSize,
		DefaultChunkOverlap:       row.DefaultChunkOverlap,
		HnswM:                     row.HnswM,
		HnswEfConstruction:        row.HnswEfConstruction,
		HnswEfSearch:              row.HnswEfSearch,
		RateLimitEnabled:          row.RateLimitEnabled,
		RateLimitPerMinute:        row.RateLimitPerMinute,
		BrandingName:              textStr(row.BrandingName),
		BrandingLogoURL:           textStr(row.BrandingLogoURL),
		CurrentEmbeddingModel:     textStr(row.CurrentEmbeddingModel),
		DashboardStatsHours:       row.DashboardStatsHours,
		KnowledgeS3MaxObjects:     row.KnowledgeS3MaxObjects,
		KnowledgeS3MaxEnqueue:     row.KnowledgeS3MaxEnqueue,
		KnowledgeS3EnqueueBatch:   row.KnowledgeS3EnqueueBatch,
		KnowledgeIngestMaxPending: row.KnowledgeIngestMaxPending,
		TokenQuotaTimezone:        row.TokenQuotaTimezone,
		ExtractionMode:            row.ExtractionMode,
		ExtractionOcrEnabled:      row.ExtractionOcrEnabled,
		ExtractionMaxBytes:        row.ExtractionMaxBytes,
		MaxConcurrentJobs:         row.MaxConcurrentJobs,
		JobRetentionDays:          row.JobRetentionDays,
		ShowPoweredBy:             row.ShowPoweredBy,
		DefaultUserTokenQuota:     BytesToMap(row.DefaultUserTokenQuota),
		DefaultAgentTokenQuota:    BytesToMap(row.DefaultAgentTokenQuota),
		DefaultLLMTokenQuota:      BytesToMap(row.DefaultLLMTokenQuota),
		BrandTheme:                BytesToMap(row.BrandTheme),
		AutoscalingConfig:         BytesToMap(row.AutoscalingConfig),
		LLMProviderDefaults:       BytesToMap(row.LLMProviderDefaults),
		SetupCompletedAt:              setupCompletedExport(row.SetupCompletedAt),
		SetupIntent:                   BytesToMap(row.SetupIntent),
		EvalHardGateEnabled:           boolPtr(row.EvalHardGateEnabled),
		TokenQuotaWarnPercent:         row.TokenQuotaWarnPercent,
		AlertDefaultRecipients:        bytesToStringSlice(row.AlertDefaultRecipients),
		AlertRules:                    BytesToMap(row.AlertRules),
		ModelPrices:                   BytesToMap(row.ModelPrices),
		MemoryConfig:                  stripMemoryConfigSecrets(BytesToMap(row.MemoryConfig)),
		RuntimeConfig:                 BytesToMap(row.RuntimeConfig),
		EvalOperationalConfig:         BytesToMap(row.EvalOperationalConfig),
		BifrostBreakerConfig:          BytesToMap(row.BifrostBreakerConfig),
		HnswPartialMinChunks:          row.HnswPartialMinChunks,
		KnowledgeDownloadMaxBytes:     row.KnowledgeDownloadMaxBytes,
		DataProductBindRequiresPassed: boolPtr(row.DataProductBindRequiresPassed),
	}
	return nil
}

func (e *Exporter) loadLLMs(ctx context.Context, inv *Inventory) error {
	rows, err := e.Q.ListLLMs(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: llms: %w", err)
	}
	idToName := make(map[uuid.UUID]string, len(rows))
	for _, r := range rows {
		idToName[r.ID] = r.Name
	}
	for _, row := range rows {
		extraMap := BytesToMap(row.Extra)
		if llmgateway.IsPoolLLM(row) {
			extraMap = exportPoolExtra(extraMap, idToName)
		}
		def := LLMDef{
			Name:            row.Name,
			Provider:        row.Provider,
			ModelName:       row.ModelName,
			BaseURL:         textStr(row.BaseURL),
			Enabled:         row.Enabled,
			ReasoningEffort: textStr(row.ReasoningEffort),
			Extra:           extraMap,
			TokenQuota:      BytesToMap(row.TokenQuota),
			// Secrets live on llm_providers since migration 00094: the
			// exported LLM never carries (nor references) an api_key.
			HasAPIKey: false,
		}
		if row.MaxInputTokens.Valid {
			v := row.MaxInputTokens.Int32
			def.MaxInputTokens = &v
		}
		if row.MaxOutputTokens.Valid {
			v := row.MaxOutputTokens.Int32
			def.MaxOutputTokens = &v
		}
		if row.Temperature.Valid {
			v := row.Temperature.Float64
			def.Temperature = &v
		}
		inv.LLMs = append(inv.LLMs, def)
	}
	return nil
}

func (e *Exporter) loadToolGroups(ctx context.Context, inv *Inventory) error {
	rows, err := e.Q.ListToolGroups(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: tool_groups: %w", err)
	}
	for _, row := range rows {
		inv.ToolGroups = append(inv.ToolGroups, ToolGroupDef{
			Name:        row.Name,
			Slug:        row.Slug,
			Description: textStr(row.Description),
			IsSystem:    row.IsSystem,
		})
	}
	return nil
}

func (e *Exporter) loadTools(ctx context.Context, inv *Inventory) error {
	rows, err := e.Q.ListTools(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: tools: %w", err)
	}
	groupSlug := map[uuid.UUID]string{}
	groups, err := e.Q.ListToolGroups(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: tool_groups for tools: %w", err)
	}
	for _, g := range groups {
		groupSlug[g.ID] = g.Slug
	}
	for _, row := range rows {
		_, has := RedactDatasourceConfig(row.Config)
		inv.Tools = append(inv.Tools, ToolDef{
			Name:        row.Name,
			ToolType:    row.ToolType,
			Description: textStr(row.Description),
			Enabled:     row.Enabled,
			Group:       groupSlug[row.GroupID],
			Tags:        row.Tags,
			Config:      BytesToMap(row.Config),
			HasSecret:   has,
		})
	}
	return nil
}

func (e *Exporter) loadMCP(ctx context.Context, inv *Inventory) error {
	rows, err := e.Q.ListMCPServers(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: mcp_servers: %w", err)
	}
	for _, row := range rows {
		_, has := RedactDatasourceConfig(row.Config)
		inv.MCPServers = append(inv.MCPServers, MCPServerDef{
			Name:      row.Name,
			URL:       row.URL,
			Enabled:   row.Enabled,
			Config:    BytesToMap(row.Config),
			HasSecret: has,
		})
	}
	return nil
}

func (e *Exporter) loadSandboxes(ctx context.Context, inv *Inventory) error {
	rows, err := e.Q.ListSandboxes(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: sandboxes: %w", err)
	}
	mcpName := map[uuid.UUID]string{}
	mcps, err := e.Q.ListMCPServers(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: mcp for sandboxes: %w", err)
	}
	for _, m := range mcps {
		mcpName[m.ID] = m.Name
	}
	for _, row := range rows {
		def := SandboxDef{
			Name:            row.Name,
			RuntimeLanguage: row.RuntimeLanguage,
			Config:          BytesToMap(row.Config),
		}
		if row.MCPServerID.Valid {
			def.MCPServerName = mcpName[row.MCPServerID.UUID]
		}
		cmds, err := e.Q.ListSandboxCommands(ctx, row.ID)
		if err != nil {
			return fmt.Errorf("configbundle: sandbox commands %s: %w", row.Name, err)
		}
		for _, c := range cmds {
			def.Commands = append(def.Commands, SandboxCommandDef{
				Name:                c.Name,
				Description:         textStr(c.Description),
				InputSchema:         BytesToMap(c.InputSchema),
				OutputSchema:        BytesToMap(c.OutputSchema),
				SourceCode:          c.SourceCode,
				SourceLanguage:      c.SourceLanguage,
				Enabled:             c.Enabled,
				ExecutionTimeoutSec: c.ExecutionTimeoutSec,
			})
		}
		inv.Sandboxes = append(inv.Sandboxes, def)
	}
	return nil
}

func (e *Exporter) loadKnowledge(ctx context.Context, inv *Inventory) error {
	llmByID := map[uuid.UUID]string{}
	llms, err := e.Q.ListLLMs(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: llms for knowledge: %w", err)
	}
	for _, l := range llms {
		llmByID[l.ID] = l.Name
	}
	dsByID := map[uuid.UUID]string{}
	dss, err := e.Q.ListDatasources(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: datasources for knowledge: %w", err)
	}
	for _, d := range dss {
		dsByID[d.ID] = d.Name
	}
	offset := int32(0)
	for {
		rows, err := e.Q.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: listPageSize, Offset: offset})
		if err != nil {
			return fmt.Errorf("configbundle: knowledge: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			s3cfg, err := secretjson.Open(row.S3InlineConfig, row.S3InlineSecretEnc)
			if err != nil {
				return fmt.Errorf("configbundle: knowledge %s s3: %w", row.Name, err)
			}
			drivecfg, err := secretjson.Open(row.DriveInlineConfig, row.DriveInlineSecretEnc)
			if err != nil {
				return fmt.Errorf("configbundle: knowledge %s drive: %w", row.Name, err)
			}
			gitcfg, err := secretjson.Open(row.GitInlineConfig, row.GitInlineSecretEnc)
			if err != nil {
				return fmt.Errorf("configbundle: knowledge %s git: %w", row.Name, err)
			}
			webcfg, err := secretjson.Open(row.WebInlineConfig, row.WebInlineSecretEnc)
			if err != nil {
				return fmt.Errorf("configbundle: knowledge %s web: %w", row.Name, err)
			}
			m365cfg, err := secretjson.Open(row.Microsoft365InlineConfig, row.Microsoft365InlineSecretEnc)
			if err != nil {
				return fmt.Errorf("configbundle: knowledge %s m365: %w", row.Name, err)
			}
			def := KnowledgeDef{
				Slug:                       row.Slug,
				Name:                       row.Name,
				Description:                textStr(row.Description),
				SourceType:                 row.SourceType,
				S3Prefix:                   textStr(row.S3Prefix),
				S3Bucket:                   textStr(row.S3Bucket),
				S3ConnectionMode:           textStr(row.S3ConnectionMode),
				SyncSchedule:               textStr(row.SyncSchedule),
				DriveConnectionMode:        textStr(row.DriveConnectionMode),
				DriveFolderID:              textStr(row.DriveFolderID),
				GitConnectionMode:          textStr(row.GitConnectionMode),
				GitPathPrefix:              textStr(row.GitPathPrefix),
				GitBranch:                  textStr(row.GitBranch),
				Microsoft365ConnectionMode: textStr(row.Microsoft365ConnectionMode),
				Microsoft365FolderPath:     textStr(row.Microsoft365FolderPath),
				Microsoft365FilePattern:    row.Microsoft365FilePattern,
				Microsoft365Recursive:      row.Microsoft365Recursive,
				Microsoft365SiteID:         textStr(row.Microsoft365SiteID),
				Microsoft365DriveID:        textStr(row.Microsoft365DriveID),
				ExtractionMode:             row.ExtractionMode,
				ExtractionOcrMode:          row.ExtractionOcrMode,
				DiscoveryProfile:           row.DiscoveryProfile,
				GraphWriteEnabled:          row.GraphWriteEnabled,
				GraphConfig:                BytesToMap(row.GraphConfig),
				S3InlineConfig:             BytesToMap(s3cfg),
				DriveInlineConfig:          BytesToMap(drivecfg),
				GitInlineConfig:            BytesToMap(gitcfg),
				WebInlineConfig:            BytesToMap(webcfg),
				Microsoft365InlineConfig:   BytesToMap(m365cfg),
			}
			if row.EmbeddingLLMID.Valid {
				def.EmbeddingLLM = llmByID[row.EmbeddingLLMID.UUID]
			}
			if row.DatasourceID.Valid {
				def.DatasourceName = dsByID[row.DatasourceID.UUID]
			}
			inv.Knowledge = append(inv.Knowledge, def)
		}
		if int32(len(rows)) < listPageSize {
			break
		}
		offset += listPageSize
	}
	return nil
}

func (e *Exporter) loadDatasources(ctx context.Context, inv *Inventory) error {
	rows, err := e.Q.ListDatasources(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: datasources: %w", err)
	}
	for _, row := range rows {
		cfg, err := datasources.OpenStoredConfig(row.Config, row.ConfigSecretEnc)
		if err != nil {
			return fmt.Errorf("configbundle: datasource %s: %w", row.Name, err)
		}
		_, has := RedactDatasourceConfig(cfg)
		inv.Datasources = append(inv.Datasources, DatasourceDef{
			Slug:      row.Slug,
			Name:      row.Name,
			Kind:      row.Kind,
			Config:    BytesToMap(cfg),
			HasSecret: has,
		})
	}
	return nil
}

func (e *Exporter) loadDataRetrievers(ctx context.Context, inv *Inventory) error {
	rows, err := e.Q.ListDataRetrievers(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: data_retrievers: %w", err)
	}
	dsByID := map[uuid.UUID]string{}
	dss, err := e.Q.ListDatasources(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: datasources for retrievers: %w", err)
	}
	for _, d := range dss {
		dsByID[d.ID] = d.Name
	}
	knowByID := map[uuid.UUID]string{}
	offset := int32(0)
	for {
		ks, err := e.Q.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: listPageSize, Offset: offset})
		if err != nil {
			return fmt.Errorf("configbundle: knowledge for retrievers: %w", err)
		}
		if len(ks) == 0 {
			break
		}
		for _, k := range ks {
			knowByID[k.ID] = k.Name
		}
		if int32(len(ks)) < listPageSize {
			break
		}
		offset += listPageSize
	}
	for _, row := range rows {
		var cols []string
		if len(row.ContentColumns) > 0 {
			_ = json.Unmarshal(row.ContentColumns, &cols)
		}
		inv.DataRetrievers = append(inv.DataRetrievers, DataRetrieverDef{
			Name:                row.Name,
			Type:                row.Type,
			Datasource:          dsByID[row.DatasourceID],
			Knowledge:           knowByID[row.KnowledgeID],
			ContentColumns:      cols,
			Incremental:         row.Incremental,
			Enabled:             row.Enabled,
			SQLQuery:            textStr(row.SQLQuery),
			IncrementalSQLQuery: textStr(row.IncrementalSQLQuery),
			FolderPath:          textStr(row.FolderPath),
			FilePattern:         textStr(row.FilePattern),
			Recursive:           row.Recursive,
			CronExpression:      textStr(row.CronExpression),
		})
	}
	return nil
}

func (e *Exporter) loadAgents(ctx context.Context, inv *Inventory) error {
	llmByID := map[uuid.UUID]string{}
	llms, err := e.Q.ListLLMs(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: llms for agents: %w", err)
	}
	for _, l := range llms {
		llmByID[l.ID] = l.Name
	}
	knowByID := map[uuid.UUID]string{}
	offset := int32(0)
	for {
		ks, err := e.Q.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: listPageSize, Offset: offset})
		if err != nil {
			return fmt.Errorf("configbundle: knowledge for agents: %w", err)
		}
		if len(ks) == 0 {
			break
		}
		for _, k := range ks {
			knowByID[k.ID] = k.Name
		}
		if int32(len(ks)) < listPageSize {
			break
		}
		offset += listPageSize
	}

	dpByID := map[uuid.UUID]string{}
	if dps, derr := e.Q.ListAllDataProducts(ctx); derr == nil {
		for _, dp := range dps {
			dpByID[dp.ID] = dp.Name
		}
	}
	glossByID := map[uuid.UUID]string{}
	if gls, gerr := e.Q.ListGlossaryFiltered(ctx, db.ListGlossaryFilteredParams{}); gerr == nil {
		for _, g := range gls {
			glossByID[g.ID] = g.Term
		}
	}

	offset = 0
	for {
		rows, err := e.Q.ListAgents(ctx, db.ListAgentsParams{Limit: listPageSize, Offset: offset})
		if err != nil {
			return fmt.Errorf("configbundle: agents: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			def := AgentDef{
				Indicator:           row.Indicator,
				Name:                row.Name,
				AgentType:           row.AgentType,
				SystemPrompt:        textStr(row.SystemPrompt),
				Description:         textStr(row.Description),
				Enabled:             row.Enabled,
				ChatMemoryLimit:     row.ChatMemoryLimit,
				RagMode:             row.RagMode,
				RequireRagCitation:  row.RequireRagCitation,
				ReasoningEffort:     textStr(row.ReasoningEffort),
				OrchestrationConfig:  BytesToMap(row.OrchestrationConfig),
				TokenQuota:           BytesToMap(row.TokenQuota),
				RunBudget:            BytesToMap(row.RunBudget),
				ContextPolicy:        BytesToMap(row.ContextPolicy),
				CostCenter:           row.CostCenter,
				StreamResponses:      boolPtr(row.StreamResponses),
				ShowExecutionSteps:   boolPtr(row.ShowExecutionSteps),
				RequireLiteralQuotes: row.RequireLiteralQuotes,
				PiiPolicy:            row.PiiPolicy,
				ToolHitl:             BytesToMap(row.ToolHitl),
				ToolPolicy:           BytesToMap(row.ToolPolicy),
				OutputSchema:         BytesToMap(row.OutputSchema),
				SandboxConfig:        BytesToMap(row.SandboxConfig),
			}
			if row.LLMID.Valid {
				def.LLMName = llmByID[row.LLMID.UUID]
			}
			if row.Temperature.Valid {
				v := row.Temperature.Float64
				def.Temperature = &v
			}
			for _, kid := range row.KnowledgeIds {
				if name := knowByID[kid]; name != "" {
					def.Knowledge = append(def.Knowledge, name)
				}
			}
			for _, dpid := range row.DataProductIds {
				if name := dpByID[dpid]; name != "" {
					def.DataProducts = append(def.DataProducts, name)
				}
			}
			for _, gid := range row.GlossaryIds {
				if term := glossByID[gid]; term != "" {
					def.Glossary = append(def.Glossary, term)
				}
			}
			tools, err := e.Q.ListDirectToolsForAgent(ctx, row.ID)
			if err != nil {
				return fmt.Errorf("configbundle: agent tools %s: %w", row.Indicator, err)
			}
			for _, t := range tools {
				def.Tools = append(def.Tools, t.Name)
			}
			groups, err := e.Q.ListAgentToolGroups(ctx, row.ID)
			if err != nil {
				return fmt.Errorf("configbundle: agent tool_groups %s: %w", row.Indicator, err)
			}
			for _, g := range groups {
				def.ToolGroups = append(def.ToolGroups, g.Slug)
			}
			inv.Agents = append(inv.Agents, def)
		}
		if int32(len(rows)) < listPageSize {
			break
		}
		offset += listPageSize
	}
	return nil
}

func setupCompletedExport(t pgtype.Timestamptz) string {
	if !t.Valid {
		return ""
	}
	return t.Time.UTC().Format(time.RFC3339)
}

func textStr(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

func (e *Exporter) loadDataProducts(ctx context.Context, inv *Inventory) error {
	rows, err := e.Q.ListAllDataProducts(ctx)
	if err != nil {
		return fmt.Errorf("configbundle: data_products: %w", err)
	}
	dsByID := map[uuid.UUID]string{}
	if dss, derr := e.Q.ListDatasources(ctx); derr == nil {
		for _, d := range dss {
			dsByID[d.ID] = d.Name
		}
	}
	knowByID := e.loadKnowledgeIDMap(ctx)
	for _, row := range rows {
		sc := BytesToMap(row.SourceConfig)
		dsName := ""
		if sc != nil {
			if rawID, ok := sc["datasource_id"].(string); ok {
				if uid, perr := uuid.Parse(rawID); perr == nil {
					if name := dsByID[uid]; name != "" {
						dsName = name
						delete(sc, "datasource_id")
					}
				}
			}
		}
		def := DataProductDef{
			Name:              row.Name,
			DisplayName:       row.DisplayName,
			Description:       textStr(row.Description),
			Version:           row.Version,
			Status:            row.Status,
			Kind:              row.Kind,
			OwnerFunction:     textStr(row.OwnerFunction),
			Formula:           textStr(row.Formula),
			Grain:             textStr(row.Grain),
			Anchors:           bytesToAny(row.Anchors),
			SourceType:        row.SourceType,
			Datasource:        dsName,
			SourceConfig:      sc,
			PiiHandling:       textStr(row.PiiHandling),
			QualityRules:      bytesToAny(row.QualityRules),
			AttributeSchema:   bytesToAny(row.AttributeSchema),
			RecordsEnabled:    row.RecordsEnabled,
			ProductKey:        textStr(row.ProductKey),
			ConsumptionPolicy: row.ConsumptionPolicy,
			FailClosed:        row.FailClosed,
		}
		if row.KnowledgeID.Valid {
			def.Knowledge = knowByID[row.KnowledgeID.UUID]
		}
		if links, lerr := e.Q.ListDataProductKnowledgeLinks(ctx, row.ID); lerr == nil {
			for _, l := range links {
				if kname := knowByID[l.KnowledgeID]; kname != "" {
					def.KnowledgeSources = append(def.KnowledgeSources, DataProductKnowledgeLinkDef{
						Knowledge:            kname,
						MaterializeOnReindex: l.MaterializeOnReindex,
						ExtractConfig:        BytesToMap(l.ExtractConfig),
					})
				}
			}
		}
		inv.DataProducts = append(inv.DataProducts, def)
	}
	return nil
}

func (e *Exporter) loadGlossary(ctx context.Context, inv *Inventory) error {
	rows, err := e.Q.ListGlossaryFiltered(ctx, db.ListGlossaryFilteredParams{})
	if err != nil {
		return fmt.Errorf("configbundle: glossary: %w", err)
	}
	knowByID := e.loadKnowledgeIDMap(ctx)
	dpByID := map[uuid.UUID]string{}
	if dps, derr := e.Q.ListAllDataProducts(ctx); derr == nil {
		for _, dp := range dps {
			dpByID[dp.ID] = dp.Name
		}
	}
	for _, row := range rows {
		def := GlossaryDef{
			Term:          row.Term,
			Definition:    row.Definition,
			Synonyms:      row.Synonyms,
			Context:       textStr(row.Context),
			OwnerFunction: textStr(row.OwnerFunction),
			Status:        row.Status,
		}
		if row.KnowledgeID.Valid {
			def.Knowledge = knowByID[row.KnowledgeID.UUID]
		}
		if row.DataProductID.Valid {
			def.DataProduct = dpByID[row.DataProductID.UUID]
		}
		inv.Glossary = append(inv.Glossary, def)
	}
	return nil
}

func (e *Exporter) loadOAuthClients(ctx context.Context, inv *Inventory) error {
	if db.Pool == nil {
		return nil
	}
	rows, err := db.Pool.Query(ctx,
		"SELECT client_id, name, redirect_uris, allowed_origins, allowed_scopes, is_public, enabled FROM gratia.oauth_clients ORDER BY client_id")
	if err != nil {
		return fmt.Errorf("configbundle: oauth_clients: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c OAuthClientDef
		if err := rows.Scan(&c.ClientID, &c.Name, &c.RedirectURIs, &c.AllowedOrigins, &c.AllowedScopes, &c.IsPublic, &c.Enabled); err != nil {
			return fmt.Errorf("configbundle: oauth_clients scan: %w", err)
		}
		inv.OAuthClients = append(inv.OAuthClients, c)
	}
	return rows.Err()
}

func (e *Exporter) loadKnowledgeIDMap(ctx context.Context) map[uuid.UUID]string {
	out := map[uuid.UUID]string{}
	offset := int32(0)
	for {
		ks, err := e.Q.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: listPageSize, Offset: offset})
		if err != nil || len(ks) == 0 {
			break
		}
		for _, k := range ks {
			out[k.ID] = k.Name
		}
		if int32(len(ks)) < listPageSize {
			break
		}
		offset += listPageSize
	}
	return out
}

func boolPtr(v bool) *bool { return &v }

func bytesToStringSlice(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

func bytesToAny(b []byte) interface{} {
	if len(b) == 0 {
		return nil
	}
	var v interface{}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil
	}
	if m, ok := v.(map[string]interface{}); ok && len(m) == 0 {
		return nil
	}
	if a, ok := v.([]interface{}); ok && len(a) == 0 {
		return nil
	}
	return v
}

func stripMemoryConfigSecrets(m map[string]interface{}) map[string]interface{} {
	RedactJSONMap(m)
	return m
}
