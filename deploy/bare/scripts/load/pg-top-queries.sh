#!/usr/bin/env bash
# Top queries from pg_stat_statements (run on VPS or via docker exec).
set -euo pipefail
PSQL="${PSQL:-docker exec gratiamesh-postgres psql -U gratiamesh -d gratiamesh -v ON_ERROR_STOP=1}"
$PSQL -c "
SELECT calls,
       round(mean_exec_time::numeric, 2) AS mean_ms,
       round(total_exec_time::numeric, 0) AS total_ms,
       rows,
       left(regexp_replace(query, E'[\\n\\r\\t]+', ' ', 'g'), 140) AS query
FROM pg_stat_statements
WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
ORDER BY total_exec_time DESC
LIMIT 20;
"
