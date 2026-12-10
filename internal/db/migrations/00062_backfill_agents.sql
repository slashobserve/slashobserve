-- +goose Up
UPDATE agents
SET name = name || ' (' || left(id::text, 8) || ')'
WHERE owner_id IS NOT NULL AND lower(name) = 'observer';

INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, builtin, created_at, updated_at)
SELECT w.id, 'Observer', 'user', 1, true, w.created_at, w.created_at
FROM workspaces w
WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = w.id AND a.builtin AND a.owner_id IS NULL);

UPDATE agents
SET builtin = true
WHERE NOT builtin AND owner_id IS NOT NULL AND grant_id IS NULL AND service_account_id IS NULL;

INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, grant_id, service_account_id, created_at, updated_at)
WITH used AS (
    SELECT workspace_id, 'grant' AS kind, assigned_id AS id FROM agent_requests WHERE assigned_kind = 'grant'
    UNION SELECT workspace_id, 'grant', agent_grant_id FROM thread_mentions WHERE agent_grant_id IS NOT NULL
    UNION SELECT workspace_id, 'grant', agent_id FROM threads WHERE agent_kind = 'grant'
    UNION SELECT workspace_id, 'service_account', assigned_id FROM agent_requests WHERE assigned_kind = 'service_account'
    UNION SELECT workspace_id, 'service_account', agent_service_account_id FROM thread_mentions WHERE agent_service_account_id IS NOT NULL
    UNION SELECT workspace_id, 'service_account', agent_id FROM threads WHERE agent_kind = 'service_account'
    UNION SELECT workspace_id, 'service_account', owner_id FROM chats WHERE owner_kind = 'service_account'
    UNION SELECT workspace_id, 'service_account', id FROM service_accounts WHERE takes_runs
),
candidates AS (
    SELECT g.workspace_id, g.id AS grant_id, NULL::uuid AS service_account_id, coalesce(c.name, 'Connected agent') AS base, g.created_at
    FROM oauth_grants g
    JOIN used u ON u.kind = 'grant' AND u.workspace_id = g.workspace_id AND u.id = g.id
    LEFT JOIN oauth_clients c ON c.id = g.client_id
    WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = g.workspace_id AND a.grant_id = g.id)
    UNION ALL
    SELECT s.workspace_id, NULL::uuid, s.id, s.name, s.created_at
    FROM service_accounts s
    JOIN used u ON u.kind = 'service_account' AND u.workspace_id = s.workspace_id AND u.id = s.id
    WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = s.workspace_id AND a.service_account_id = s.id)
),
ranked AS (
    SELECT *, row_number() OVER (PARTITION BY workspace_id, lower(base) ORDER BY created_at, coalesce(grant_id, service_account_id)) AS rn
    FROM candidates
)
SELECT r.workspace_id,
    CASE WHEN r.rn = 1 AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = r.workspace_id AND lower(a.name) = lower(r.base))
        THEN r.base
        ELSE left(r.base, 100) || ' (' || left(coalesce(r.grant_id, r.service_account_id)::text, 8) || ')'
    END,
    'user', 1, r.grant_id, r.service_account_id, r.created_at, r.created_at
FROM ranked r;

-- +goose Down
DELETE FROM agents WHERE owner_id IS NULL;

UPDATE agents SET name = substr(name, 1, 8)
WHERE owner_id IS NOT NULL AND name ~* '^observer \([0-9a-f]{8}\)$' AND substr(name, 11, 8) = left(id::text, 8);
