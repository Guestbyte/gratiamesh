-- name: CreateDiscoveryRun :one
INSERT INTO gratia.discovery_runs (knowledge_id, profile, status)
VALUES ($1, $2, 'running')
RETURNING *;

-- name: CompleteDiscoveryRun :one
UPDATE gratia.discovery_runs
SET status = sqlc.arg('status'),
    finished_at = now(),
    error_text = sqlc.narg('error_text'),
    details = COALESCE(sqlc.narg('details')::jsonb, details)
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: GetDiscoveryRunByID :one
SELECT * FROM gratia.discovery_runs WHERE id = $1;

-- name: ListDiscoveryRunsByKnowledge :many
SELECT * FROM gratia.discovery_runs
WHERE knowledge_id = $1
ORDER BY started_at DESC
LIMIT $2 OFFSET $3;

-- name: CountActiveDiscoveryRunsForKnowledge :one
SELECT COUNT(*)::bigint FROM gratia.discovery_runs
WHERE knowledge_id = $1 AND status = 'running';

-- name: UpsertDiscoveryFinding :one
INSERT INTO gratia.discovery_findings (
    knowledge_id, run_id, document_id, finding_type, status,
    payload, evidence, confidence, detected_by, fingerprint
) VALUES (
    $1, $2, $3, $4, 'suggested', $5, $6, $7, $8, $9
)
ON CONFLICT (knowledge_id, fingerprint) DO UPDATE SET
    run_id = EXCLUDED.run_id,
    evidence = EXCLUDED.evidence,
    confidence = GREATEST(gratia.discovery_findings.confidence, EXCLUDED.confidence),
    updated_at = now()
WHERE gratia.discovery_findings.status = 'suggested'
RETURNING *;

-- name: GetDiscoveryFindingByID :one
SELECT * FROM gratia.discovery_findings
WHERE id = sqlc.arg('id') AND knowledge_id = sqlc.arg('knowledge_id');

-- name: ListDiscoveryFindingsByKnowledge :many
SELECT * FROM gratia.discovery_findings
WHERE knowledge_id = sqlc.arg('knowledge_id')
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('finding_type')::text IS NULL OR finding_type = sqlc.narg('finding_type'))
ORDER BY
  CASE status
    WHEN 'suggested' THEN 0
    WHEN 'in_review' THEN 1
    WHEN 'validated' THEN 2
    ELSE 3
  END,
  confidence DESC,
  created_at DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountDiscoveryFindingsByKnowledge :one
SELECT COUNT(*)::bigint FROM gratia.discovery_findings
WHERE knowledge_id = sqlc.arg('knowledge_id')
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('finding_type')::text IS NULL OR finding_type = sqlc.narg('finding_type'));

-- name: UpdateDiscoveryFinding :one
UPDATE gratia.discovery_findings
SET status = COALESCE(sqlc.narg('status'), status),
    owner_function = COALESCE(sqlc.narg('owner_function'), owner_function),
    pii_handling = COALESCE(sqlc.narg('pii_handling'), pii_handling),
    payload = COALESCE(sqlc.narg('payload')::jsonb, payload),
    updated_at = now()
WHERE id = sqlc.arg('id') AND knowledge_id = sqlc.arg('knowledge_id')
RETURNING *;
