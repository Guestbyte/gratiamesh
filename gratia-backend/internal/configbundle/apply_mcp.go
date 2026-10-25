package configbundle

import (
	"context"
	"fmt"
	"gratia/internal/datasources"
	"gratia/internal/db"

	"github.com/jackc/pgx/v5"
)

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
