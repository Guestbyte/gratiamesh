-- Manual sanity checks after load (search_path = meridian)
SET search_path TO meridian, public;

-- 1) Counts
SELECT 'agents' AS t, count(*) FROM agents
UNION ALL SELECT 'adjusters', count(*) FROM adjusters
UNION ALL SELECT 'policyholders', count(*) FROM policyholders
UNION ALL SELECT 'policies', count(*) FROM policies
UNION ALL SELECT 'claims', count(*) FROM claims;

-- 2) Open reserve by country (3-way join)
SELECT h.country, count(*) AS open_claims, sum(c.reserve) AS open_reserve
FROM claims c
JOIN policyholders h ON h.id = c.holder_id
WHERE c.status = 'open'
GROUP BY h.country
ORDER BY open_reserve DESC;

-- 3) Premium written by agent
SELECT a.id, a.name, a.agency, count(p.id) AS policies, sum(p.annual_premium) AS premium
FROM agents a
JOIN policies p ON p.agent_id = a.id
GROUP BY a.id, a.name, a.agency
ORDER BY premium DESC;

-- 4) Claims with policy premium (multi-hop fact)
SELECT c.id, c.status, c.paid, p.id AS policy_id, p.annual_premium, h.name AS holder
FROM claims c
JOIN policies p ON p.id = c.policy_id
JOIN policyholders h ON h.id = c.holder_id
ORDER BY c.paid DESC
LIMIT 10;

-- 5) View smoke
SELECT claim_id, status, holder_name, agent_name, annual_premium
FROM v_claim_detail
WHERE status = 'open'
LIMIT 5;
