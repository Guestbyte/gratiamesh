package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/sandbox/operator"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const MaxArtifactBytes = 25 * 1024 * 1024 // 25 MB (matches storage.Store.Put)

// PublishArtifact extracts a regular file from /workspace, stores it in SeaweedFS,
// and records its versioned metadata in gratia.agent_sandbox_artifacts.
func PublishArtifact(
	ctx context.Context,
	queries *db.Queries,
	rt operator.WorkspaceRuntime,
	session db.GratiaAgentSandboxSession,
	gs GlobalSettings,
	runID uuid.UUID,
	toolCallID string,
	relPath string,
	displayName string,
) (db.GratiaAgentSandboxArtifact, bool, error) {
	if queries == nil || rt == nil {
		return db.GratiaAgentSandboxArtifact{}, false, fmt.Errorf("artifact publisher unavailable")
	}
	if !storage.Default().Enabled() {
		return db.GratiaAgentSandboxArtifact{}, false, fmt.Errorf("object storage (SeaweedFS) is required to publish sandbox artifacts")
	}
	// Idempotent per (run_id, tool_call_id) on job retries.
	if runID != uuid.Nil && toolCallID != "" {
		if existing, err := queries.GetAgentSandboxArtifactByRunToolCall(ctx, db.GetAgentSandboxArtifactByRunToolCallParams{
			RunID:      runID,
			ToolCallID: toolCallID,
		}); err == nil {
			return existing, true, nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaAgentSandboxArtifact{}, false, err
		}
	}

	cleanRel, err := operator.ValidateWorkspaceRelPath(relPath)
	if err != nil {
		return db.GratiaAgentSandboxArtifact{}, false, err
	}
	data, err := rt.GetFile(ctx, session.RuntimeID.String, "workspace", cleanRel, MaxArtifactBytes)
	if err != nil {
		return db.GratiaAgentSandboxArtifact{}, false, fmt.Errorf("extract %s: %w", cleanRel, err)
	}
	if int64(len(data)) > MaxArtifactBytes {
		return db.GratiaAgentSandboxArtifact{}, false, fmt.Errorf("artifact exceeds 25 MB limit")
	}

	fileName := safeFileName(displayName, filepath.Base(cleanRel))
	ct := detectArtifactContentType(fileName, data)
	sum := sha256.Sum256(data)
	sumHex := hex.EncodeToString(sum[:])

	existingArtifacts, err := queries.ListAgentSandboxArtifactsByChat(ctx, session.ChatSessionID)
	if err != nil {
		return db.GratiaAgentSandboxArtifact{}, false, fmt.Errorf("list published artifacts: %w", err)
	}
	var latest *db.GratiaAgentSandboxArtifact
	for i := range existingArtifacts {
		a := &existingArtifacts[i]
		if a.FileName == fileName && (latest == nil || a.Version > latest.Version) {
			latest = a
		}
	}
	if latest != nil && latest.SandboxSessionID.Valid && latest.SandboxSessionID.UUID == session.ID &&
		latest.UserID == session.UserID && latest.Sha256 == sumHex &&
		(!latest.ExpiresAt.Valid || latest.ExpiresAt.Time.After(time.Now().UTC())) {
		return *latest, true, nil
	}

	totalBytes, err := queries.TotalAgentSandboxArtifactsBytes(ctx)
	if err == nil && totalBytes >= gs.MaxArtifactTotalBytes {
		return db.GratiaAgentSandboxArtifact{}, false, fmt.Errorf("platform artifact storage quota exceeded (%d MB)", gs.MaxArtifactTotalBytes/(1024*1024))
	}

	ver, err := queries.NextAgentSandboxArtifactVersion(ctx, db.NextAgentSandboxArtifactVersionParams{
		ChatSessionID: session.ChatSessionID,
		FileName:      fileName,
	})
	if err != nil {
		ver = 1
	}

	artID := uuid.New()
	storageKey := fmt.Sprintf("agent-sandbox/%s/%s/%s", session.ChatSessionID.String(), artID.String(), fileName)
	if err := storage.Default().Put(ctx, storageKey, ct, data); err != nil {
		return db.GratiaAgentSandboxArtifact{}, false, fmt.Errorf("upload artifact to storage: %w", err)
	}

	sources := session.DataManifest
	if len(sources) == 0 {
		sources = []byte("[]")
	}
	if toolCallID == "" {
		toolCallID = artID.String()
	}
	row, err := queries.CreateAgentSandboxArtifact(ctx, db.CreateAgentSandboxArtifactParams{
		SandboxSessionID: uuid.NullUUID{UUID: session.ID, Valid: true},
		ChatSessionID:    session.ChatSessionID,
		UserID:           session.UserID,
		RunID:            runID,
		ToolCallID:       toolCallID,
		FileName:         fileName,
		Version:          ver,
		ContentType:      ct,
		SizeBytes:        int64(len(data)),
		Sha256:           sumHex,
		StorageKey:       storageKey,
		Sources:          sources,
	})
	if err != nil {
		// Roll back SeaweedFS object if DB insert fails.
		_ = storage.Default().Delete(context.Background(), storageKey)
		return db.GratiaAgentSandboxArtifact{}, false, fmt.Errorf("save artifact metadata: %w", err)
	}

	metrics.AddAgentSandboxArtifactBytes(int64(len(data)))
	audit.Record(ctx, queries, audit.Event{
		Action:       "agent_sandbox.artifact_published",
		ResourceType: "agent_sandbox_artifact",
		ResourceID:   row.ID.String(),
		ResourceName: fileName,
		Summary:      fmt.Sprintf("Published %s v%d (%d bytes)", fileName, ver, len(data)),
		Detail: map[string]any{
			"chat_session_id": session.ChatSessionID.String(),
			"agent_id":        session.AgentID.String(),
			"sha256":          sumHex,
			"size_bytes":      len(data),
		},
	})
	return row, false, nil
}

func detectArtifactContentType(fileName string, data []byte) string {
	ext := strings.ToLower(filepath.Ext(fileName))
	switch ext {
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".csv":
		return "text/csv; charset=utf-8"
	case ".parquet":
		return "application/vnd.apache.parquet"
	case ".pdf":
		return "application/pdf"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".svg":
		return "image/svg+xml"
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".json":
		return "application/json"
	case ".zip":
		return "application/zip"
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return http.DetectContentType(data)
}

// WriteSafeArtifactHeaders sets download headers: HTML/SVG/JS are ALWAYS served as attachment
// with X-Content-Type-Options: nosniff so they never execute inline inside the chat.
func WriteSafeArtifactHeaders(w http.ResponseWriter, fileName, contentType string) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Type", contentType)
	safe := safeFileName(fileName, "artifact")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", safe))
}
