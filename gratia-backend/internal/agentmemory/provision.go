package agentmemory

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// SyncMemory provisions the backend project and agent credentials for one memory.
func SyncMemory(ctx context.Context, q *db.Queries, memoryID uuid.UUID) error {
	mem, err := q.GetAgentMemoryByID(ctx, memoryID)
	if err != nil {
		return err
	}
	cfgRaw, err := q.GetMemoryConfig(ctx)
	if err != nil {
		return err
	}
	cfg, err := ParseRuntimeConfig(cfgRaw)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		_, _ = q.UpdateAgentMemoryProvision(ctx, db.UpdateAgentMemoryProvisionParams{
			ID:        memoryID,
			Status:    "failed",
			LastError: pgtype.Text{String: "memory.enabled is false", Valid: true},
		})
		metrics.IncMemorySync("disabled")
		return fmt.Errorf("memory disabled")
	}

	project := strings.TrimSpace(mem.BackendProject.String)
	if project == "" {
		project = "memory-" + mem.Slug
	}
	workspace := strings.TrimSpace(mem.BackendWorkspace)
	if workspace == "" {
		workspace = "default"
	}

	prov, err := NewProvisioner(cfg)
	if err != nil {
		_, _ = q.UpdateAgentMemoryProvision(ctx, db.UpdateAgentMemoryProvisionParams{
			ID:             memoryID,
			Status:         "failed",
			BackendProject: pgtype.Text{String: project, Valid: true},
			LastError:      pgtype.Text{String: err.Error(), Valid: true},
		})
		metrics.IncMemorySync("failed")
		return err
	}

	if err := prov.EnsureMemoryProject(ctx, workspace, project); err != nil {
		_, _ = q.UpdateAgentMemoryProvision(ctx, db.UpdateAgentMemoryProvisionParams{
			ID:             memoryID,
			Status:         "failed",
			BackendProject: pgtype.Text{String: project, Valid: true},
			LastError:      pgtype.Text{String: err.Error(), Valid: true},
		})
		metrics.IncMemorySync("failed")
		return err
	}

	members, err := q.ListAgentMemoryMembers(ctx, memoryID)
	if err != nil {
		return err
	}
	var syncErr error
	for _, m := range members {
		principal := agentPrincipal(m.AgentID.String())
		key, err := prov.EnsureAgentCredential(ctx, principal)
		if err != nil {
			syncErr = err
			continue
		}
		level := "read"
		if m.Access == "write" {
			level = "write"
		}
		if err := prov.GrantProject(ctx, principal, workspace, project, level); err != nil {
			syncErr = err
		}
		enc, err := webhooks.EncryptSecret(key)
		if err != nil {
			return err
		}
		_, err = q.UpsertAgentMemoryCredential(ctx, db.UpsertAgentMemoryCredentialParams{
			AgentID:   m.AgentID,
			Principal: principal,
			APIKeyEnc: enc,
			Status:    "ready",
			LastError: pgtype.Text{},
			RotatedAt: pgtype.Timestamptz{},
		})
		if err != nil {
			return err
		}
	}

	status := "ready"
	lastErr := pgtype.Text{}
	if syncErr != nil {
		status = "failed"
		lastErr = pgtype.Text{String: syncErr.Error(), Valid: true}
	}
	_, err = q.UpdateAgentMemoryProvision(ctx, db.UpdateAgentMemoryProvisionParams{
		ID:             memoryID,
		Status:         status,
		BackendProject: pgtype.Text{String: project, Valid: true},
		LastError:      lastErr,
	})
	if err != nil {
		return err
	}
	if status == "ready" {
		metrics.IncMemorySync("ready")
	} else {
		metrics.IncMemorySync("failed")
	}
	return nil
}

// PatchMemoryConfig merges settings from admin UI.
func PatchMemoryConfig(ctx context.Context, q *db.Queries, patch RuntimeConfig, rootTokenPlain string) error {
	raw, err := q.GetMemoryConfig(ctx)
	if err != nil {
		return err
	}
	cur, err := ParseRuntimeConfig(raw)
	if err != nil {
		return err
	}
	if patch.BackendURL != "" {
		cur.BackendURL = strings.TrimRight(patch.BackendURL, "/")
	}
	cur.Enabled = patch.Enabled
	if patch.DockerContainer != "" {
		cur.DockerContainer = patch.DockerContainer
	}
	if strings.TrimSpace(patch.ProvisionMode) != "" {
		cur.ProvisionMode = strings.TrimSpace(patch.ProvisionMode)
	}
	if strings.TrimSpace(rootTokenPlain) != "" {
		enc, err := webhooks.EncryptSecret(rootTokenPlain)
		if err != nil {
			return err
		}
		cur.RootTokenEnc = base64.StdEncoding.EncodeToString(enc)
		cur.HasRootToken = true
	}
	encoded, err := json.Marshal(cur)
	if err != nil {
		return err
	}
	return q.UpdateMemoryConfig(ctx, encoded)
}
