package configbundle

import (
	"context"
	"fmt"
	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/toolgroups"

	"github.com/jackc/pgx/v5"
)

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
