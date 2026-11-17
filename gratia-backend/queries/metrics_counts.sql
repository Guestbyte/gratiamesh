-- name: CountTools :one
SELECT COUNT(*)::bigint FROM gratia.tools;

-- name: CountMCPServers :one
SELECT COUNT(*)::bigint FROM gratia.mcp_servers;

-- name: CountDataRetrievers :one
SELECT COUNT(*)::bigint FROM gratia.data_retrievers;

-- name: CountAPIKeys :one
SELECT COUNT(*)::bigint FROM gratia.api_keys WHERE enabled = true;

-- name: CountAgentChannelsEnabled :one
SELECT COUNT(*)::bigint FROM gratia.agent_channels WHERE enabled = true;

-- name: CountBackgroundJobsByStatus :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs WHERE status = $1;

-- name: CountEnabledAgents :one
SELECT COUNT(*)::bigint FROM gratia.agents WHERE enabled = true;

-- name: CountEnabledLLMs :one
SELECT COUNT(*)::bigint FROM gratia.llms WHERE enabled = true;
