-- name: EnqueueBackgroundJob :one
INSERT INTO gratia.background_jobs (kind, args, max_attempts, scheduled_at, priority)
VALUES (
    $1,
    $2,
    $3,
    COALESCE(sqlc.narg('scheduled_at')::timestamptz, now()),
    COALESCE(sqlc.narg('priority')::smallint, 0)
)
RETURNING *;

-- name: EnqueueBackgroundJobDedupe :one
-- Enqueue with a dedupe_key: skips insertion (DO NOTHING) when an equivalent
-- job is already pending or running. Returns no rows (pgx.ErrNoRows) on
-- conflict, matching the partial unique index predicate.
INSERT INTO gratia.background_jobs (kind, args, max_attempts, scheduled_at, priority, dedupe_key)
VALUES (
    $1,
    $2,
    $3,
    COALESCE(sqlc.narg('scheduled_at')::timestamptz, now()),
    COALESCE(sqlc.narg('priority')::smallint, 0),
    sqlc.narg('dedupe_key')
)
ON CONFLICT (dedupe_key) WHERE dedupe_key IS NOT NULL AND status IN ('pending','running')
DO NOTHING
RETURNING *;

-- name: ClaimNextBackgroundJob :one
UPDATE gratia.background_jobs
SET status = 'running',
    attempts = attempts + 1,
    started_at = now(),
    worker_id = @worker_id::text,
    heartbeat_at = now(),
    last_error = NULL
WHERE id = (
    SELECT id FROM gratia.background_jobs AS j
    WHERE j.status = 'pending'
      AND j.scheduled_at <= now()
      AND NOT EXISTS (
          SELECT 1 FROM gratia.background_job_kind_policy AS p
          WHERE p.kind = j.kind AND p.paused = true
      )
      AND (SELECT COUNT(*)::bigint FROM gratia.background_jobs
           WHERE status = 'running' AND worker_id = @worker_id::text) < @max_running::bigint
      -- Per-kind fleet cap (NULL max_running = unlimited). Stops one kind
      -- from overlapping all worker slots (ingest starvation / LLM burn).
      AND (
          SELECT COUNT(*)::bigint FROM gratia.background_jobs
          WHERE status = 'running' AND kind = j.kind
      ) < COALESCE(
          (SELECT p.max_running FROM gratia.background_job_kind_policy AS p WHERE p.kind = j.kind),
          2147483647
      )
    ORDER BY
        LEAST(
            10,
            priority + GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (now() - created_at)) / 900.0))::int
        ) DESC,
        scheduled_at ASC,
        id ASC
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
RETURNING *;

-- name: TouchBackgroundJobHeartbeat :execrows
-- Zero rows means this worker no longer owns the job (reclaimed or finished).
UPDATE gratia.background_jobs
SET heartbeat_at = now()
WHERE id = @id AND status = 'running' AND worker_id = @worker_id;

-- name: CompleteBackgroundJob :exec
UPDATE gratia.background_jobs
SET status = 'completed', completed_at = now()
WHERE id = $1;

-- name: CompleteRunningBackgroundJob :execrows
UPDATE gratia.background_jobs
SET status = 'completed',
    completed_at = now(),
    worker_id = NULL,
    heartbeat_at = NULL
WHERE id = $1
  AND status = 'running'
  AND worker_id = $2;

-- name: FailBackgroundJob :exec
UPDATE gratia.background_jobs
SET status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'pending' END,
    last_error = $2,
    scheduled_at = CASE WHEN attempts >= max_attempts THEN scheduled_at ELSE now() + interval '30 seconds' END,
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE id = $1;

-- name: FailRunningBackgroundJob :execrows
UPDATE gratia.background_jobs
SET status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'pending' END,
    last_error = @last_error,
    scheduled_at = CASE WHEN attempts >= max_attempts THEN scheduled_at ELSE now() + interval '30 seconds' END,
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL,
    completed_at = CASE WHEN attempts >= max_attempts THEN now() ELSE NULL END
WHERE id = @id
  AND status = 'running'
  AND worker_id = @worker_id;

-- name: FailRunningBackgroundJobPermanent :execrows
-- Non-retryable worker error (ErrPermanent): force DLQ without +30s churn.
UPDATE gratia.background_jobs
SET status = 'failed',
    attempts = GREATEST(attempts, max_attempts),
    last_error = @last_error,
    completed_at = now(),
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE id = @id
  AND status = 'running'
  AND worker_id = @worker_id;

-- name: CountPendingBackgroundJobsByKind :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs
WHERE kind = $1 AND status IN ('pending', 'running');

-- name: FailExtraPendingBackgroundJobsByKind :execrows
UPDATE gratia.background_jobs AS j
SET status = 'failed',
    completed_at = now(),
    last_error = COALESCE(j.last_error, 'superseded duplicate background job'),
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE j.kind = $1
  AND j.status = 'pending'
  AND EXISTS (
      SELECT 1 FROM gratia.background_jobs AS r
      WHERE r.kind = j.kind AND r.status = 'running'
  );

-- name: ReclaimStaleRunningBackgroundJobsByKind :execrows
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
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE status = 'running'
  AND kind = $1
  AND COALESCE(heartbeat_at, started_at) IS NOT NULL
  AND COALESCE(heartbeat_at, started_at) < now() - make_interval(secs => @stale_secs::int);

-- name: CountPendingSyncJobsForKnowledge :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs AS j
WHERE j.kind IN (
        'SyncKnowledgeS3Job',
        'SyncKnowledgeDriveJob',
        'SyncKnowledgeGitJob',
        'SyncKnowledgeWebJob',
        'SyncKnowledgeRSSJob',
        'SyncKnowledgeMicrosoft365Job',
        'SyncKnowledgeAzureBlobJob',
        'SyncKnowledgeSFTPJob'
    )
  AND j.status IN ('pending', 'running')
  AND (j.args->>'knowledge_id')::uuid = @kid::uuid;

-- name: CountPendingSyncJobsForKnowledgeKindPhase :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs AS j
WHERE j.kind = @kind
  AND j.status = 'pending'
  AND (j.args->>'knowledge_id')::uuid = @kid::uuid
  AND COALESCE(NULLIF(trim(j.args->>'phase'), ''), 'list') = COALESCE(NULLIF(trim(@phase), ''), 'list');

-- name: CancelExtraPendingSyncJobsForKnowledge :execrows
WITH keep AS (
    SELECT j.id
    FROM gratia.background_jobs AS j
    WHERE j.kind = @kind
      AND j.status = 'pending'
      AND (j.args->>'knowledge_id')::uuid = @kid::uuid
      AND COALESCE(NULLIF(trim(j.args->>'phase'), ''), 'list') = COALESCE(NULLIF(trim(@phase), ''), 'list')
    ORDER BY j.scheduled_at DESC NULLS LAST, j.id DESC
    LIMIT 1
)
UPDATE gratia.background_jobs AS j
SET status = 'failed',
    completed_at = now(),
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL,
    last_error = COALESCE(j.last_error, 'superseded duplicate sync job')
WHERE j.kind = @kind
  AND j.status = 'pending'
  AND (j.args->>'knowledge_id')::uuid = @kid::uuid
  AND COALESCE(NULLIF(trim(j.args->>'phase'), ''), 'list') = COALESCE(NULLIF(trim(@phase), ''), 'list')
  AND j.id NOT IN (SELECT id FROM keep);

-- name: CountPendingIngestJobsForKnowledge :one
SELECT COUNT(*)::bigint
FROM gratia.background_jobs j
INNER JOIN gratia.knowledge_documents d ON d.id = (j.args->>'document_id')::uuid
WHERE d.knowledge_id = $1
  AND j.kind = 'IngestKnowledgeDocumentJob'
  AND (
    j.status = 'pending'
    OR (
      j.status = 'running'
      AND d.status NOT IN ('ready', 'error')
    )
  );

-- name: CountPendingReindexJobsForKnowledge :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs AS j
WHERE j.kind = 'ReindexKnowledgeJob'
  AND j.status IN ('pending', 'running')
  AND (j.args->>'knowledge_id')::uuid = @kid::uuid;

-- name: CountPendingDiscoveryJobsForKnowledge :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs AS j
WHERE j.kind = 'DiscoverKnowledgeJob'
  AND j.status IN ('pending', 'running')
  AND (j.args->>'knowledge_id')::uuid = @kid::uuid;

-- name: CountRunningIngestJobsForKnowledge :one
SELECT COUNT(*)::bigint
FROM gratia.background_jobs j
INNER JOIN gratia.knowledge_documents d ON d.id = (j.args->>'document_id')::uuid
WHERE d.knowledge_id = $1
  AND j.kind = 'IngestKnowledgeDocumentJob'
  AND j.status = 'running'
  AND d.status NOT IN ('ready', 'error');

-- name: CompleteIngestJobsForReadyDocumentsByKnowledge :execrows
UPDATE gratia.background_jobs j
SET status = 'completed',
    completed_at = now(),
    worker_id = NULL,
    heartbeat_at = NULL
FROM gratia.knowledge_documents d
WHERE d.id = (j.args->>'document_id')::uuid
  AND d.knowledge_id = $1
  AND j.kind = 'IngestKnowledgeDocumentJob'
  AND j.status IN ('pending', 'running')
  AND d.status IN ('ready', 'error');

-- name: CompleteIngestJobsForTerminalDocumentIngestJobs :execrows
UPDATE gratia.background_jobs j
SET status = 'completed',
    completed_at = now(),
    worker_id = NULL,
    heartbeat_at = NULL
FROM gratia.knowledge_documents d
WHERE d.id = (j.args->>'document_id')::uuid
  AND j.kind = 'IngestKnowledgeDocumentJob'
  AND j.status IN ('pending', 'running')
  AND d.status IN ('ready', 'error');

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
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE status = 'running'
  AND COALESCE(heartbeat_at, started_at) IS NOT NULL
  AND COALESCE(heartbeat_at, started_at) < now() - make_interval(secs => @stale_secs::int);

-- name: ReclaimOrphanedRunningBackgroundJobs :execrows
-- Jobs claimed but never heartbeated again (worker died or claim pile-up).
UPDATE gratia.background_jobs
SET status = CASE
        WHEN attempts >= max_attempts THEN 'failed'
        ELSE 'pending'
    END,
    last_error = CASE
        WHEN attempts >= max_attempts THEN COALESCE(last_error, 'orphaned running job (no heartbeat)')
        ELSE 'orphaned running job requeued'
    END,
    completed_at = CASE WHEN attempts >= max_attempts THEN now() ELSE NULL END,
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE status = 'running'
  AND heartbeat_at IS NOT NULL
  AND started_at IS NOT NULL
  AND heartbeat_at = started_at
  AND started_at < now() - make_interval(secs => @orphan_secs::int);

-- name: PurgeOldBackgroundJobs :execrows
-- Drops jobs of any status whose created_at is older than retention_days.
DELETE FROM gratia.background_jobs
WHERE created_at < now() - make_interval(days => @retention_days::int);

-- name: ListBackgroundJobsAdmin :many
SELECT * FROM gratia.background_jobs
WHERE (
    sqlc.narg('status')::text IS NULL
    OR sqlc.narg('status')::text = ''
    OR sqlc.narg('status')::text = 'all'
    OR status = sqlc.narg('status')::text
)
AND (
    sqlc.narg('kind')::text IS NULL
    OR sqlc.narg('kind')::text = ''
    OR kind = sqlc.narg('kind')::text
)
AND (
    sqlc.narg('search')::text IS NULL
    OR sqlc.narg('search')::text = ''
    OR kind ILIKE '%' || sqlc.narg('search')::text || '%'
    OR COALESCE(last_error, '') ILIKE '%' || sqlc.narg('search')::text || '%'
    OR args::text ILIKE '%' || sqlc.narg('search')::text || '%'
    OR id::text ILIKE '%' || sqlc.narg('search')::text || '%'
)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountBackgroundJobsAdmin :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs
WHERE (
    sqlc.narg('status')::text IS NULL
    OR sqlc.narg('status')::text = ''
    OR sqlc.narg('status')::text = 'all'
    OR status = sqlc.narg('status')::text
)
AND (
    sqlc.narg('kind')::text IS NULL
    OR sqlc.narg('kind')::text = ''
    OR kind = sqlc.narg('kind')::text
)
AND (
    sqlc.narg('search')::text IS NULL
    OR sqlc.narg('search')::text = ''
    OR kind ILIKE '%' || sqlc.narg('search')::text || '%'
    OR COALESCE(last_error, '') ILIKE '%' || sqlc.narg('search')::text || '%'
    OR args::text ILIKE '%' || sqlc.narg('search')::text || '%'
    OR id::text ILIKE '%' || sqlc.narg('search')::text || '%'
);

-- name: GetBackgroundJobByID :one
SELECT * FROM gratia.background_jobs WHERE id = $1;

-- name: FindEvalRunBackgroundJob :one
SELECT *
FROM gratia.background_jobs
WHERE kind = 'EvalRunJob'
  AND status IN ('pending', 'running')
  AND (args->>'run_id') = sqlc.arg(run_id)::text
ORDER BY id DESC
LIMIT 1;

-- name: BackgroundJobsSummary :many
SELECT status, COUNT(*)::bigint AS count
FROM gratia.background_jobs
GROUP BY status
ORDER BY status;

-- name: BackgroundJobsCountByKind :many
SELECT
    kind,
    COUNT(*) FILTER (WHERE status = 'pending')::bigint AS pending,
    COUNT(*) FILTER (WHERE status = 'running')::bigint AS running,
    COUNT(*) FILTER (WHERE status = 'failed')::bigint AS failed,
    COUNT(*) FILTER (WHERE status = 'completed')::bigint AS completed
FROM gratia.background_jobs
GROUP BY kind
ORDER BY kind;

-- name: RequeueBackgroundJob :execrows
UPDATE gratia.background_jobs
SET status = 'pending',
    attempts = 0,
    last_error = NULL,
    scheduled_at = now(),
    started_at = NULL,
    completed_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE id = $1 AND status IN ('failed', 'completed', 'running');

-- name: CancelBackgroundJob :execrows
UPDATE gratia.background_jobs
SET status = 'failed',
    last_error = COALESCE(last_error, 'cancelled by admin'),
    completed_at = now(),
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE id = $1 AND status IN ('pending', 'running');

-- name: DeleteBackgroundJobAdmin :execrows
DELETE FROM gratia.background_jobs WHERE id = $1 AND status IN ('completed', 'failed');

-- name: BulkDeleteBackgroundJobs :execrows
DELETE FROM gratia.background_jobs
WHERE id = ANY(@ids::bigint[])
  AND status IN ('completed', 'failed');

-- name: DeleteBackgroundJobsAdminByFilter :execrows
DELETE FROM gratia.background_jobs
WHERE status IN ('completed', 'failed')
  AND (
    sqlc.narg('status')::text IS NULL
    OR sqlc.narg('status')::text = ''
    OR status = sqlc.narg('status')::text
  )
  AND (
    sqlc.narg('kind')::text IS NULL
    OR sqlc.narg('kind')::text = ''
    OR kind = sqlc.narg('kind')::text
  )
  AND (
    sqlc.narg('search')::text IS NULL
    OR sqlc.narg('search')::text = ''
    OR kind ILIKE '%' || sqlc.narg('search')::text || '%'
    OR COALESCE(last_error, '') ILIKE '%' || sqlc.narg('search')::text || '%'
    OR args::text ILIKE '%' || sqlc.narg('search')::text || '%'
  );

-- name: BulkRequeueBackgroundJobs :execrows
UPDATE gratia.background_jobs
SET status = 'pending',
    attempts = 0,
    last_error = NULL,
    scheduled_at = now(),
    started_at = NULL,
    completed_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE id = ANY(@ids::bigint[])
  AND status IN ('failed', 'completed', 'running');

-- name: BulkCancelBackgroundJobs :execrows
UPDATE gratia.background_jobs
SET status = 'failed',
    last_error = COALESCE(last_error, 'cancelled by admin'),
    completed_at = now(),
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE id = ANY(@ids::bigint[])
  AND status IN ('pending', 'running');

-- name: CancelBackgroundJobsAdminByFilter :execrows
UPDATE gratia.background_jobs
SET status = 'failed',
    last_error = COALESCE(last_error, 'cancelled by admin (bulk filter)'),
    completed_at = now(),
    started_at = NULL,
    worker_id = NULL,
    heartbeat_at = NULL
WHERE status IN ('pending', 'running')
  AND (
    sqlc.narg('status')::text IS NULL
    OR sqlc.narg('status')::text = ''
    OR status = sqlc.narg('status')::text
  )
  AND (
    sqlc.narg('kind')::text IS NULL
    OR sqlc.narg('kind')::text = ''
    OR kind = sqlc.narg('kind')::text
  )
  AND (
    sqlc.narg('search')::text IS NULL
    OR sqlc.narg('search')::text = ''
    OR kind ILIKE '%' || sqlc.narg('search')::text || '%'
    OR COALESCE(last_error, '') ILIKE '%' || sqlc.narg('search')::text || '%'
    OR args::text ILIKE '%' || sqlc.narg('search')::text || '%'
  );
