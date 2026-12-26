package configbundle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gratia/internal/db"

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
	if err := applyDataProducts(ctx, q, inv.DataProducts); err != nil {
		return err
	}
	if err := applyGlossary(ctx, q, inv.Glossary); err != nil {
		return err
	}
	if err := applyAgents(ctx, q, inv.Agents); err != nil {
		return err
	}
	if err := applyOAuthClients(ctx, inv.OAuthClients); err != nil {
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
