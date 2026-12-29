package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"time"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/sandbox/operator"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SnapshotRecord represents one per-(agent, user) persistent workspace archive in SeaweedFS.
type SnapshotRecord struct {
	ID          uuid.UUID `json:"id"`
	AgentID     uuid.UUID `json:"agent_id"`
	UserID      uuid.UUID `json:"user_id"`
	NetworkMode string    `json:"network_mode"`
	StorageKey  string    `json:"storage_key"`
	SizeBytes   int64     `json:"size_bytes"`
	Sha256      string    `json:"sha256"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	LastUsedAt  time.Time `json:"last_used_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func snapshotStorageKey(agentID, userID uuid.UUID) string {
	return fmt.Sprintf("sandbox-snapshots/%s/%s/workspace.tar.gz", agentID.String(), userID.String())
}

// GetSnapshot returns the persistent snapshot metadata for (agentID, userID), or nil if none exists.
func (m *Manager) GetSnapshot(ctx context.Context, agentID, userID uuid.UUID) (*SnapshotRecord, error) {
	if m.Pool == nil {
		return nil, nil
	}
	var s SnapshotRecord
	err := m.Pool.QueryRow(ctx, `
		SELECT id, agent_id, user_id, network_mode, storage_key, size_bytes, sha256, created_at, updated_at, last_used_at, expires_at
		FROM gratia.agent_sandbox_snapshots
		WHERE agent_id = $1 AND user_id = $2
	`, agentID, userID).Scan(
		&s.ID, &s.AgentID, &s.UserID, &s.NetworkMode, &s.StorageKey, &s.SizeBytes, &s.Sha256,
		&s.CreatedAt, &s.UpdatedAt, &s.LastUsedAt, &s.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// ListSnapshots returns persistent snapshots ordered by last_used_at DESC (admin view).
func (m *Manager) ListSnapshots(ctx context.Context, limit int) ([]SnapshotRecord, error) {
	if m.Pool == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := m.Pool.Query(ctx, `
		SELECT id, agent_id, user_id, network_mode, storage_key, size_bytes, sha256, created_at, updated_at, last_used_at, expires_at
		FROM gratia.agent_sandbox_snapshots
		ORDER BY last_used_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SnapshotRecord
	for rows.Next() {
		var s SnapshotRecord
		if err := rows.Scan(&s.ID, &s.AgentID, &s.UserID, &s.NetworkMode, &s.StorageKey, &s.SizeBytes, &s.Sha256,
			&s.CreatedAt, &s.UpdatedAt, &s.LastUsedAt, &s.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// DeleteSnapshot removes the persistent snapshot for (agentID, userID) from SeaweedFS and PostgreSQL.
func (m *Manager) DeleteSnapshot(ctx context.Context, agentID, userID uuid.UUID, reason string) (bool, error) {
	if m.Pool == nil {
		return false, nil
	}
	var key string
	var id uuid.UUID
	err := m.Pool.QueryRow(ctx, `
		DELETE FROM gratia.agent_sandbox_snapshots
		WHERE agent_id = $1 AND user_id = $2
		RETURNING id, storage_key
	`, agentID, userID).Scan(&id, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if key != "" && storage.Default().Enabled() {
		_ = storage.Default().Delete(ctx, key)
	}
	if m.Queries != nil {
		audit.Record(ctx, m.Queries, audit.Event{
			Action:       "agent_sandbox.snapshot_deleted",
			ResourceType: "agent_sandbox_snapshot",
			ResourceID:   id.String(),
			Summary:      "Deleted persistent workspace snapshot: " + reason,
			Detail:       map[string]any{"agent_id": agentID.String(), "user_id": userID.String(), "reason": reason},
		})
	}
	return true, nil
}

// DeleteSnapshotByID removes one snapshot by its primary key (admin action).
func (m *Manager) DeleteSnapshotByID(ctx context.Context, id uuid.UUID, reason string) (bool, error) {
	if m.Pool == nil {
		return false, nil
	}
	var agentID, userID uuid.UUID
	var key string
	err := m.Pool.QueryRow(ctx, `
		DELETE FROM gratia.agent_sandbox_snapshots
		WHERE id = $1
		RETURNING agent_id, user_id, storage_key
	`, id).Scan(&agentID, &userID, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if key != "" && storage.Default().Enabled() {
		_ = storage.Default().Delete(ctx, key)
	}
	if m.Queries != nil {
		audit.Record(ctx, m.Queries, audit.Event{
			Action:       "agent_sandbox.snapshot_deleted",
			ResourceType: "agent_sandbox_snapshot",
			ResourceID:   id.String(),
			Summary:      "Deleted persistent workspace snapshot: " + reason,
			Detail:       map[string]any{"agent_id": agentID.String(), "user_id": userID.String(), "reason": reason},
		})
	}
	return true, nil
}

// InvalidateSnapshotsForAgent deletes all persistent snapshots of an agent (called on network mode change or agent deletion).
func (m *Manager) InvalidateSnapshotsForAgent(ctx context.Context, agentID uuid.UUID, reason string) (int, error) {
	if m.Pool == nil {
		return 0, nil
	}
	rows, err := m.Pool.Query(ctx, `
		DELETE FROM gratia.agent_sandbox_snapshots
		WHERE agent_id = $1
		RETURNING storage_key
	`, agentID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil && k != "" {
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		if storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, k)
		}
	}
	if len(keys) > 0 && m.Queries != nil {
		audit.Record(ctx, m.Queries, audit.Event{
			Action:       "agent_sandbox.snapshots_invalidated",
			ResourceType: "agent",
			ResourceID:   agentID.String(),
			Summary:      fmt.Sprintf("Invalidated %d persistent workspace snapshot(s): %s", len(keys), reason),
			Detail:       map[string]any{"count": len(keys), "reason": reason},
		})
	}
	return len(keys), nil
}

// DeleteSnapshotsForUser deletes all persistent snapshots of a user (called before user deletion).
func (m *Manager) DeleteSnapshotsForUser(ctx context.Context, userID uuid.UUID, reason string) (int, error) {
	if m.Pool == nil {
		return 0, nil
	}
	rows, err := m.Pool.Query(ctx, `
		DELETE FROM gratia.agent_sandbox_snapshots
		WHERE user_id = $1
		RETURNING storage_key
	`, userID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil && k != "" {
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		if storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, k)
		}
	}
	return len(keys), nil
}

// RestoreSessionSnapshot restores the user's persistent /workspace snapshot for the agent.
// Security invariant: a snapshot created under a different network mode (e.g. none -> internet)
// is NEVER restored; it is deleted and audited so private offline data cannot leak online.
func (m *Manager) RestoreSessionSnapshot(ctx context.Context, sess db.GratiaAgentSandboxSession, cfg Config, gs GlobalSettings) error {
	if cfg.Lifecycle != LifecyclePersistent || m.Pool == nil || !storage.Default().Enabled() {
		return nil
	}
	if m.Runtime.RuntimeName() != "docker" {
		return operator.ErrPersistenceDockerOnly
	}
	snap, err := m.GetSnapshot(ctx, sess.AgentID, sess.UserID)
	if err != nil || snap == nil {
		return err
	}
	if !snap.ExpiresAt.IsZero() && !snap.ExpiresAt.After(time.Now().UTC()) {
		_, _ = m.DeleteSnapshot(ctx, sess.AgentID, sess.UserID, "expired_on_restore")
		return nil
	}
	if snap.NetworkMode != cfg.Network.Mode {
		_, _ = m.DeleteSnapshot(ctx, sess.AgentID, sess.UserID, "network_mode_mismatch")
		if m.Queries != nil {
			audit.Record(ctx, m.Queries, audit.Event{
				Action:       "agent_sandbox.snapshot_mode_mismatch",
				ResourceType: "agent_sandbox_session",
				ResourceID:   sess.ID.String(),
				Summary:      fmt.Sprintf("Discarded persistent snapshot: mode changed %s -> %s", snap.NetworkMode, cfg.Network.Mode),
				Detail:       map[string]any{"agent_id": sess.AgentID.String(), "user_id": sess.UserID.String(), "snapshot_mode": snap.NetworkMode, "session_mode": cfg.Network.Mode},
			})
		}
		return nil
	}
	maxBytes := gs.MaxSnapshotBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxSnapshotBytes
	}
	data, _, err := storage.Default().GetLimited(ctx, snap.StorageKey, maxBytes)
	if err != nil {
		log.Printf("[workspace] restore snapshot get %s failed: %v", snap.StorageKey, err)
		return nil
	}
	if err := m.Runtime.ImportWorkspaceTar(ctx, sess.RuntimeID.String, data); err != nil {
		return fmt.Errorf("restore persistent workspace: %w", err)
	}
	retDays := gs.SnapshotRetentionDays
	if retDays <= 0 {
		retDays = DefaultSnapshotRetentionDays
	}
	_, _ = m.Pool.Exec(ctx, `
		UPDATE gratia.agent_sandbox_snapshots
		SET last_used_at = now(), expires_at = now() + ($3 * interval '1 day')
		WHERE id = $1 AND user_id = $2
	`, snap.ID, sess.UserID, retDays)
	if m.Queries != nil {
		audit.Record(ctx, m.Queries, audit.Event{
			Action:       "agent_sandbox.snapshot_restored",
			ResourceType: "agent_sandbox_session",
			ResourceID:   sess.ID.String(),
			Summary:      fmt.Sprintf("Restored persistent workspace snapshot (%d bytes)", len(data)),
			Detail:       map[string]any{"agent_id": sess.AgentID.String(), "user_id": sess.UserID.String(), "size_bytes": len(data), "network_mode": cfg.Network.Mode},
		})
	}
	return nil
}

// SaveSessionSnapshot archives /workspace (excluding .cache) and uploads it to SeaweedFS.
// Returns operator.ErrSnapshotTooLarge when the archive exceeds gs.MaxSnapshotBytes.
func (m *Manager) SaveSessionSnapshot(ctx context.Context, sess db.GratiaAgentSandboxSession, cfg Config, gs GlobalSettings) (int64, error) {
	if cfg.Lifecycle != LifecyclePersistent || m.Pool == nil || !storage.Default().Enabled() {
		return 0, nil
	}
	if !sess.RuntimeID.Valid || sess.RuntimeID.String == "" || m.Runtime.RuntimeName() != "docker" {
		return 0, nil
	}
	maxBytes := gs.MaxSnapshotBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxSnapshotBytes
	}
	data, err := m.Runtime.ExportWorkspaceTar(ctx, sess.RuntimeID.String, maxBytes)
	if err != nil {
		if errors.Is(err, operator.ErrSnapshotTooLarge) && m.Queries != nil {
			audit.Record(ctx, m.Queries, audit.Event{
				Action:       "agent_sandbox.snapshot_too_large",
				ResourceType: "agent_sandbox_session",
				ResourceID:   sess.ID.String(),
				Summary:      fmt.Sprintf("Skipped saving persistent snapshot: exceeds %d bytes limit", maxBytes),
				Detail:       map[string]any{"agent_id": sess.AgentID.String(), "user_id": sess.UserID.String(), "max_bytes": maxBytes},
			})
		}
		return 0, err
	}
	if len(data) == 0 {
		return 0, nil
	}
	if err := m.CheckPersistentStorageQuota(ctx, sess.UserID, sess.AgentID, int64(len(data)), gs); err != nil {
		return 0, err
	}
	key := snapshotStorageKey(sess.AgentID, sess.UserID)
	if err := storage.Default().Put(ctx, key, "application/gzip", data); err != nil {
		return 0, fmt.Errorf("upload persistent snapshot: %w", err)
	}
	sum := sha256.Sum256(data)
	sumHex := hex.EncodeToString(sum[:])
	retDays := gs.SnapshotRetentionDays
	if retDays <= 0 {
		retDays = DefaultSnapshotRetentionDays
	}
	_, err = m.Pool.Exec(ctx, `
		INSERT INTO gratia.agent_sandbox_snapshots (agent_id, user_id, network_mode, storage_key, size_bytes, sha256, updated_at, last_used_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, now(), now(), now() + ($7 * interval '1 day'))
		ON CONFLICT (agent_id, user_id) DO UPDATE SET
			network_mode = EXCLUDED.network_mode,
			storage_key  = EXCLUDED.storage_key,
			size_bytes   = EXCLUDED.size_bytes,
			sha256       = EXCLUDED.sha256,
			updated_at   = now(),
			last_used_at = now(),
			expires_at   = EXCLUDED.expires_at
	`, sess.AgentID, sess.UserID, cfg.Network.Mode, key, int64(len(data)), sumHex, retDays)
	if err != nil {
		return 0, fmt.Errorf("save snapshot metadata: %w", err)
	}
	if m.Queries != nil {
		audit.Record(ctx, m.Queries, audit.Event{
			Action:       "agent_sandbox.snapshot_saved",
			ResourceType: "agent_sandbox_session",
			ResourceID:   sess.ID.String(),
			Summary:      fmt.Sprintf("Saved persistent workspace snapshot (%d bytes)", len(data)),
			Detail:       map[string]any{"agent_id": sess.AgentID.String(), "user_id": sess.UserID.String(), "size_bytes": len(data), "network_mode": cfg.Network.Mode},
		})
	}
	return int64(len(data)), nil
}

// ReapExpiredSnapshots deletes expired persistent snapshots from SeaweedFS and PostgreSQL.
func (m *Manager) ReapExpiredSnapshots(ctx context.Context) int {
	if m.Pool == nil {
		return 0
	}
	rows, err := m.Pool.Query(ctx, `
		DELETE FROM gratia.agent_sandbox_snapshots
		WHERE expires_at < now()
		RETURNING id, storage_key
	`)
	if err != nil {
		return 0
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id uuid.UUID
		var key string
		if err := rows.Scan(&id, &key); err == nil {
			if key != "" && storage.Default().Enabled() {
				_ = storage.Default().Delete(ctx, key)
			}
			count++
		}
	}
	return count
}
