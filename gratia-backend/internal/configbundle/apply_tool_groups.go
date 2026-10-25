package configbundle

import (
	"context"
	"fmt"
	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
)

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
