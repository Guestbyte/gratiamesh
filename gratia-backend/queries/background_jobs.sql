-- name: EnqueueBackgroundJob :one
INSERT INTO gratia.background_jobs (kind, args, max_attempts, scheduled_at)
VALUES ($1, $2, $3, COALESCE(sqlc.narg('scheduled_at')::timestamptz, now()))
RETURNING *;

-- name: ClaimNextBackgroundJob :one
UPDATE gratia.background_jobs
SET status = 'running', attempts = attempts + 1, started_at = now()
WHERE id = (
    SELECT id FROM gratia.background_jobs
    WHERE status = 'pending' AND scheduled_at <= now()
    ORDER BY scheduled_at ASC
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
RETURNING *;

-- name: CompleteBackgroundJob :exec
UPDATE gratia.background_jobs
SET status = 'completed', completed_at = now()
WHERE id = $1;

-- name: FailBackgroundJob :exec
UPDATE gratia.background_jobs
SET status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'pending' END,
    last_error = $2,
    scheduled_at = CASE WHEN attempts >= max_attempts THEN scheduled_at ELSE now() + interval '30 seconds' END
WHERE id = $1;

-- name: CountPendingBackgroundJobsByKind :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs
WHERE kind = $1 AND status IN ('pending', 'running');

-- name: CountPendingSyncJobsForKnowledge :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs AS j
WHERE j.kind IN (
        'SyncKnowledgeS3Job',
        'SyncKnowledgeDriveJob',
        'SyncKnowledgeGitJob',
        'SyncKnowledgeWebJob'
    )
  AND j.status IN ('pending', 'running')
  AND (j.args->>'knowledge_id')::uuid = @kid::uuid;

-- name: CountPendingIngestJobsForKnowledge :one
SELECT COUNT(*)::bigint
FROM gratia.background_jobs j
INNER JOIN gratia.knowledge_documents d ON d.id = (j.args->>'document_id')::uuid
WHERE d.knowledge_id = $1
  AND j.kind = 'IngestKnowledgeDocumentJob'
  AND j.status IN ('pending', 'running');

-- name: CountRunningIngestJobsForKnowledge :one
SELECT COUNT(*)::bigint
FROM gratia.background_jobs j
INNER JOIN gratia.knowledge_documents d ON d.id = (j.args->>'document_id')::uuid
WHERE d.knowledge_id = $1
  AND j.kind = 'IngestKnowledgeDocumentJob'
  AND j.status = 'running';

-- name: CountRunningSyncJobsForKnowledge :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs AS j
WHERE j.kind IN (
        'SyncKnowledgeS3Job',
        'SyncKnowledgeDriveJob',
        'SyncKnowledgeGitJob',
        'SyncKnowledgeWebJob'
    )
  AND j.status = 'running'
  AND (j.args->>'knowledge_id')::uuid = @kid::uuid;

-- name: ListIngestJobStatesForKnowledge :many
SELECT (j.args->>'document_id')::uuid AS document_id, j.status
FROM gratia.background_jobs j
INNER JOIN gratia.knowledge_documents d ON d.id = (j.args->>'document_id')::uuid
WHERE d.knowledge_id = @knowledge_id::uuid
  AND j.kind = 'IngestKnowledgeDocumentJob'
  AND j.status IN ('pending', 'running');

-- name: CancelPendingIngestJobsForDocument :exec
UPDATE gratia.background_jobs
SET status = 'failed',
    last_error = 'cancelled: document removed',
    completed_at = now()
WHERE kind = 'IngestKnowledgeDocumentJob'
  AND status IN ('pending', 'running')
  AND (args->>'document_id')::uuid = @doc_id::uuid;

-- name: ReclaimStaleRunningBackgroundJobs :execrows
UPDATE gratia.background_jobs
SET status = CASE
        WHEN attempts >= max_attempts THEN 'failed'
        ELSE 'pending'
    END,
    last_error = CASE
        WHEN attempts >= max_attempts THEN COALESCE(last_error, 'stale running job recovered')
        ELSE 'stale running job requeued'
    END,
    completed_at = CASE WHEN attempts >= max_attempts THEN now() ELSE NULL END,
    started_at = NULL
WHERE status = 'running'
  AND started_at IS NOT NULL
  AND started_at < now() - make_interval(secs => @stale_secs::int);
