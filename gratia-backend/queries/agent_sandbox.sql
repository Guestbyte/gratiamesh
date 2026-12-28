-- Agent Linux workspace sandbox queries (Phase 1 MVP).

-- name: GetAgentSandboxSettings :one
SELECT agent_sandbox_settings FROM gratia.app_settings LIMIT 1;

-- name: UpdateAgentSandboxSettings :one
UPDATE gratia.app_settings
SET agent_sandbox_settings = sqlc.arg('agent_sandbox_settings')::jsonb,
    updated_at = now()
RETURNING agent_sandbox_settings;

-- name: CreateAgentSandboxSession :one
INSERT INTO gratia.agent_sandbox_sessions (
    chat_session_id, user_id, agent_id, agent_version, config_snapshot,
    runtime, runtime_id, slot, status, expires_at
)
VALUES (sqlc.arg('chat_session_id'), sqlc.arg('user_id'), sqlc.arg('agent_id'), sqlc.arg('agent_version'), sqlc.arg('config_snapshot')::jsonb, sqlc.arg('runtime'), sqlc.narg('runtime_id'), sqlc.narg('slot'), sqlc.arg('status'), sqlc.arg('expires_at'))
RETURNING *;

-- name: GetAgentSandboxSessionByID :one
SELECT * FROM gratia.agent_sandbox_sessions WHERE id = $1;

-- name: GetActiveAgentSandboxSessionByChat :one
SELECT * FROM gratia.agent_sandbox_sessions
WHERE chat_session_id = $1
  AND status IN ('queued','creating','ready','running','closing')
LIMIT 1;

-- name: GetLatestAgentSandboxSessionByChat :one
SELECT * FROM gratia.agent_sandbox_sessions
WHERE chat_session_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: ListActiveAgentSandboxSessions :many
SELECT * FROM gratia.agent_sandbox_sessions
WHERE status IN ('queued','creating','ready','running','closing')
ORDER BY created_at DESC;

-- name: ListAgentSandboxSessions :many
SELECT * FROM gratia.agent_sandbox_sessions
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountActiveAgentSandboxSessions :one
SELECT COUNT(*)::int FROM gratia.agent_sandbox_sessions
WHERE status IN ('queued','creating','ready','running','closing');

-- name: CountActiveAgentSandboxSessionsByUser :one
SELECT COUNT(*)::int FROM gratia.agent_sandbox_sessions
WHERE user_id = $1
  AND status IN ('queued','creating','ready','running','closing');

-- name: ListActiveAgentSandboxSlots :many
SELECT slot FROM gratia.agent_sandbox_sessions
WHERE slot IS NOT NULL
  AND status IN ('queued','creating','ready','running','closing');

-- name: UpdateAgentSandboxSessionState :one
UPDATE gratia.agent_sandbox_sessions
SET runtime_id = COALESCE(sqlc.narg('runtime_id'), runtime_id),
    slot = COALESCE(sqlc.narg('slot'), slot),
    status = sqlc.arg('status'),
    last_active_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateAgentSandboxSessionManifest :exec
UPDATE gratia.agent_sandbox_sessions
SET data_manifest = sqlc.arg('data_manifest')::jsonb,
    last_active_at = now()
WHERE id = $1;

-- name: UpdateAgentSandboxSessionCommands :exec
UPDATE gratia.agent_sandbox_sessions
SET commands = sqlc.arg('commands')::jsonb,
    last_active_at = now()
WHERE id = $1;

-- name: SetAgentSandboxCancelRequested :exec
UPDATE gratia.agent_sandbox_sessions
SET cancel_requested = $2
WHERE id = $1;

-- name: CloseAgentSandboxSession :exec
UPDATE gratia.agent_sandbox_sessions
SET status = $2,
    closed_at = now(),
    close_reason = $3,
    slot = NULL
WHERE id = $1;

-- name: ListExpiredAgentSandboxSessions :many
SELECT * FROM gratia.agent_sandbox_sessions
WHERE status IN ('queued','creating','ready','running')
  AND (
      expires_at <= now()
      OR last_active_at <= now() - (sqlc.arg('idle_seconds')::int * interval '1 second')
  );

-- name: ListActiveAgentSandboxSessionsByAgent :many
SELECT * FROM gratia.agent_sandbox_sessions
WHERE agent_id = $1
  AND status IN ('queued','creating','ready','running','closing');

-- name: CreateAgentSandboxArtifact :one
INSERT INTO gratia.agent_sandbox_artifacts (
    sandbox_session_id, chat_session_id, user_id, run_id, tool_call_id,
    file_name, version, content_type, size_bytes, sha256, storage_key, sources
)
VALUES (sqlc.narg('sandbox_session_id'), sqlc.arg('chat_session_id'), sqlc.arg('user_id'), sqlc.arg('run_id'), sqlc.arg('tool_call_id'), sqlc.arg('file_name'), sqlc.arg('version'), sqlc.arg('content_type'), sqlc.arg('size_bytes'), sqlc.arg('sha256'), sqlc.arg('storage_key'), sqlc.arg('sources')::jsonb)
RETURNING *;

-- name: GetAgentSandboxArtifactByID :one
SELECT * FROM gratia.agent_sandbox_artifacts WHERE id = $1;

-- name: GetAgentSandboxArtifactByRunToolCall :one
SELECT * FROM gratia.agent_sandbox_artifacts
WHERE run_id = $1 AND tool_call_id = $2;

-- name: NextAgentSandboxArtifactVersion :one
SELECT COALESCE(MAX(version), 0)::int + 1
FROM gratia.agent_sandbox_artifacts
WHERE chat_session_id = $1 AND file_name = $2;

-- name: ListAgentSandboxArtifactsByChat :many
SELECT * FROM gratia.agent_sandbox_artifacts
WHERE chat_session_id = $1
ORDER BY created_at DESC;

-- name: LinkAgentSandboxArtifactsToMessage :exec
UPDATE gratia.agent_sandbox_artifacts
SET message_id = $2
WHERE run_id = $1 AND message_id IS NULL;

-- name: TotalAgentSandboxArtifactsBytes :one
SELECT COALESCE(SUM(size_bytes), 0)::bigint FROM gratia.agent_sandbox_artifacts;

-- name: ListExpiredAgentSandboxArtifacts :many
SELECT * FROM gratia.agent_sandbox_artifacts
WHERE expires_at <= now()
LIMIT $1;

-- name: DeleteAgentSandboxArtifact :exec
DELETE FROM gratia.agent_sandbox_artifacts WHERE id = $1;
