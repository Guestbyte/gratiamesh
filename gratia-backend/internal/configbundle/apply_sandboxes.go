package configbundle

import (
	"context"
	"fmt"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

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
