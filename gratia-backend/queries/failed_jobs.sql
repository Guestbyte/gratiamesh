-- name: InsertFailedJob :one
INSERT INTO gratia.failed_jobs (job_kind, job_args, attempts, last_error, error_kind, original_id)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetFailedJobByID :one
SELECT * FROM gratia.failed_jobs WHERE id = $1;

-- name: ListFailedJobs :many
SELECT * FROM gratia.failed_jobs
WHERE ($1::text IS NULL OR job_kind = $1)
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: MarkFailedJobRetried :exec
UPDATE gratia.failed_jobs SET retried_at = now(), retried_by = $2 WHERE id = $1;

-- name: DeleteFailedJob :exec
DELETE FROM gratia.failed_jobs WHERE id = $1;

-- name: CountFailedJobs :one
SELECT COUNT(*) FROM gratia.failed_jobs WHERE ($1::text IS NULL OR job_kind = $1);
