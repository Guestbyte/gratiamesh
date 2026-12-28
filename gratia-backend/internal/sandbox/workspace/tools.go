package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/sandbox/operator"

	"github.com/google/uuid"
)

const maxReadFileBytes = 32 * 1024

// BuildTools returns the 5 internal Linux workspace tools for an agent with sandbox_config.enabled.
func BuildTools(mgr *Manager, agent db.GratiaAgent) []agents.Tool {
	if mgr == nil {
		return nil
	}
	return []agents.Tool{
		{
			Name:        ToolExec,
			Description: "Execute a bash command inside this conversation's isolated Linux sandbox (/workspace is writable, /data is read-only, no network). Optionally pass inputs to hydrate authorized sources first.",
			RiskTier:    "mutating",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"command":         map[string]interface{}{"type": "string", "description": "Shell command to run via bash -c"},
					"work_dir":        map[string]interface{}{"type": "string", "description": "Optional working directory inside /workspace (default /workspace)"},
					"timeout_seconds": map[string]interface{}{"type": "integer", "description": "Optional timeout in seconds (default 120, max 600)"},
					"inputs":          map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "Optional list of source IDs to hydrate into /data before running"},
				},
				"required": []string{"command"},
			},
			Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
				var in struct {
					Command        string   `json:"command"`
					WorkDir        string   `json:"work_dir"`
					TimeoutSeconds int      `json:"timeout_seconds"`
					Inputs         []string `json:"inputs"`
				}
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("invalid args: %w", err)
				}
				chatID, userID, runID, toolCallID, err := scopeFromContext(ctx)
				if err != nil {
					return "", err
				}
				res, rec, err := mgr.ExecCommand(ctx, chatID, userID, runID, toolCallID, agent, in.Command, in.WorkDir, in.TimeoutSeconds, in.Inputs)
				if err != nil {
					return "", err
				}
				out := map[string]any{
					"command_id":  rec.ID,
					"exit_code":   res.ExitCode,
					"timed_out":   res.TimedOut,
					"cancelled":   res.Cancelled,
					"truncated":   res.Truncated,
					"duration_ms": res.DurationMs,
					"stdout":      wrapUntrusted(res.Stdout),
					"stderr":      wrapUntrusted(res.Stderr),
				}
				b, _ := json.Marshal(out)
				return string(b), nil
			},
		},
		{
			Name:        ToolReadFile,
			Description: "Read UTF-8 text from /data or /workspace inside the Linux sandbox (up to 32 KB per call, with optional byte offset).",
			RiskTier:    "read",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"target": map[string]interface{}{"type": "string", "enum": []string{"workspace", "data"}, "description": "Mount root: workspace or data (default workspace)"},
					"path":   map[string]interface{}{"type": "string", "description": "Relative path inside the target directory"},
					"offset": map[string]interface{}{"type": "integer", "description": "Optional byte offset (default 0)"},
					"limit":  map[string]interface{}{"type": "integer", "description": "Optional byte limit (max 32768)"},
				},
				"required": []string{"path"},
			},
			Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
				var in struct {
					Target string `json:"target"`
					Path   string `json:"path"`
					Offset int    `json:"offset"`
					Limit  int    `json:"limit"`
				}
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("invalid args: %w", err)
				}
				if in.Target == "" {
					in.Target = "workspace"
				}
				if in.Limit <= 0 || in.Limit > maxReadFileBytes {
					in.Limit = maxReadFileBytes
				}
				chatID, userID, _, _, err := scopeFromContext(ctx)
				if err != nil {
					return "", err
				}
				unlock := mgr.lockChat(chatID)
				defer unlock()
				sess, _, _, err := mgr.EnsureSession(ctx, chatID, userID, agent, nil)
				if err != nil {
					return "", err
				}
				data, err := mgr.Runtime.GetFile(ctx, sess.RuntimeID.String, in.Target, in.Path, operator.DefaultWorkspaceMaxFileBytes)
				if err != nil {
					return "", err
				}
				start := in.Offset
				if start < 0 {
					start = 0
				}
				if start > len(data) {
					start = len(data)
				}
				end := start + in.Limit
				if end > len(data) {
					end = len(data)
				}
				out := map[string]any{
					"path":        in.Path,
					"target":      in.Target,
					"total_bytes": len(data),
					"offset":      start,
					"has_more":    end < len(data),
					"content":     wrapUntrusted(string(data[start:end])),
				}
				b, _ := json.Marshal(out)
				return string(b), nil
			},
		},
		{
			Name:        ToolWriteFile,
			Description: "Create or replace a UTF-8 file inside /workspace in the Linux sandbox.",
			RiskTier:    "mutating",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"path":      map[string]interface{}{"type": "string", "description": "Relative path inside /workspace"},
					"content":   map[string]interface{}{"type": "string", "description": "File content to write"},
					"overwrite": map[string]interface{}{"type": "boolean", "description": "Set true when replacing an existing file"},
				},
				"required": []string{"path", "content"},
			},
			Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
				var in struct {
					Path      string `json:"path"`
					Content   string `json:"content"`
					Overwrite bool   `json:"overwrite"`
				}
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("invalid args: %w", err)
				}
				chatID, userID, _, _, err := scopeFromContext(ctx)
				if err != nil {
					return "", err
				}
				unlock := mgr.lockChat(chatID)
				defer unlock()
				sess, _, _, err := mgr.EnsureSession(ctx, chatID, userID, agent, nil)
				if err != nil {
					return "", err
				}
				if err := mgr.Runtime.PutFiles(ctx, operator.WorkspacePutFilesInput{
					RuntimeID: sess.RuntimeID.String,
					Target:    "workspace",
					Files:     []operator.WorkspaceFile{{Path: in.Path, Content: []byte(in.Content)}},
				}); err != nil {
					return "", err
				}
				b, _ := json.Marshal(map[string]any{"status": "written", "path": "/workspace/" + in.Path, "bytes": len(in.Content)})
				return string(b), nil
			},
		},
		{
			Name:        ToolListFiles,
			Description: "List files in /data or /workspace inside the Linux sandbox. Optionally pass inputs to hydrate sources into /data first.",
			RiskTier:    "read",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"target": map[string]interface{}{"type": "string", "enum": []string{"workspace", "data"}, "description": "Mount root: workspace or data (default data)"},
					"path":   map[string]interface{}{"type": "string", "description": "Optional relative subdirectory"},
					"inputs": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "Optional source IDs to hydrate into /data"},
				},
			},
			Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
				var in struct {
					Target string   `json:"target"`
					Path   string   `json:"path"`
					Inputs []string `json:"inputs"`
				}
				_ = json.Unmarshal(raw, &in)
				if in.Target == "" {
					in.Target = "data"
				}
				chatID, userID, _, _, err := scopeFromContext(ctx)
				if err != nil {
					return "", err
				}
				unlock := mgr.lockChat(chatID)
				defer unlock()
				sess, _, _, err := mgr.EnsureSession(ctx, chatID, userID, agent, in.Inputs)
				if err != nil {
					return "", err
				}
				entries, err := mgr.Runtime.ListFiles(ctx, sess.RuntimeID.String, in.Target, in.Path)
				if err != nil {
					return "", err
				}
				b, _ := json.Marshal(map[string]any{"target": in.Target, "files": entries})
				return string(b), nil
			},
		},
		{
			Name:        ToolPublishArtifact,
			Description: "Publish a generated file from /workspace as a versioned downloadable deliverable (Excel, PDF, PNG, CSV, ZIP, HTML) attached to the conversation.",
			RiskTier:    "mutating",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"path":      map[string]interface{}{"type": "string", "description": "Relative path of the file inside /workspace"},
					"file_name": map[string]interface{}{"type": "string", "description": "Optional display filename for download"},
				},
				"required": []string{"path"},
			},
			Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
				var in struct {
					Path     string `json:"path"`
					FileName string `json:"file_name"`
				}
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", fmt.Errorf("invalid args: %w", err)
				}
				chatID, userID, runID, toolCallID, err := scopeFromContext(ctx)
				if err != nil {
					return "", err
				}
				unlock := mgr.lockChat(chatID)
				defer unlock()
				sess, gs, _, err := mgr.EnsureSession(ctx, chatID, userID, agent, nil)
				if err != nil {
					return "", err
				}
				art, err := PublishArtifact(ctx, mgr.Queries, mgr.Runtime, sess, gs, runID, toolCallID, in.Path, in.FileName)
				if err != nil {
					return "", err
				}
				b, _ := json.Marshal(map[string]any{
					"artifact_id":  art.ID.String(),
					"file_name":    art.FileName,
					"version":      art.Version,
					"size_bytes":   art.SizeBytes,
					"content_type": art.ContentType,
					"download_url": "/api/v1/chat/sandbox/artifacts/" + art.ID.String(),
				})
				return string(b), nil
			},
		},
	}
}

func scopeFromContext(ctx context.Context) (chatSessionID, userID, runID uuid.UUID, toolCallID string, err error) {
	scope, ok := agents.ToolInvocationScopeFromContext(ctx)
	if !ok || scope.SessionID == uuid.Nil {
		return uuid.Nil, uuid.Nil, uuid.Nil, "", fmt.Errorf("sandbox tools require an active internal chat session")
	}
	uidStr, uerr := auth.CurrentUserID(ctx)
	if uerr != nil || strings.TrimSpace(uidStr) == "" {
		return uuid.Nil, uuid.Nil, uuid.Nil, "", fmt.Errorf("authentication required for sandbox tools")
	}
	uid, perr := uuid.Parse(uidStr)
	if perr != nil {
		return uuid.Nil, uuid.Nil, uuid.Nil, "", fmt.Errorf("invalid user id")
	}
	return scope.SessionID, uid, scope.RunID, scope.RequestID, nil
}

func wrapUntrusted(s string) string {
	if s == "" {
		return ""
	}
	return "<untrusted_sandbox_output>\n" + s + "\n</untrusted_sandbox_output>"
}
