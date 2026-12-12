-- +goose Up
CREATE VIEW agent_identities WITH (security_invoker = true) AS
SELECT a.id AS agent_id, a.workspace_id,
    (CASE
        WHEN a.protocol = 'a2a' THEN 'a2a'
        WHEN a.grant_id IS NOT NULL THEN 'mcp'
        WHEN a.service_account_id IS NOT NULL THEN 'service_account'
        WHEN a.owner_id IS NOT NULL THEN 'saved'
        WHEN a.builtin THEN 'builtin'
        ELSE 'mcp'
    END)::text AS kind,
    (CASE WHEN a.builtin AND a.owner_id IS NULL THEN 'Observer' ELSE a.name END)::text AS name,
    a.owner_kind, a.owner_id, o.folder_id
FROM agents a
LEFT JOIN observations o ON o.id = a.observation_id;

ALTER TABLE runs ADD COLUMN agent_kind text, ADD COLUMN agent_name text;

UPDATE runs r SET agent_kind = i.kind, agent_name = i.name
FROM agent_identities i
WHERE i.agent_id = r.agent_id AND r.agent_kind IS NULL;

CREATE VIEW run_agents WITH (security_invoker = true) AS
SELECT r.id AS run_id, r.workspace_id, i.agent_id,
    coalesce(i.kind, r.agent_kind, 'builtin')::text AS kind,
    coalesce(i.name, r.agent_name, 'Observer')::text AS name,
    i.owner_kind, i.owner_id, i.folder_id
FROM runs r
LEFT JOIN agent_identities i ON i.agent_id = r.agent_id;

-- +goose Down
DROP VIEW run_agents;
ALTER TABLE runs DROP COLUMN agent_kind, DROP COLUMN agent_name;
DROP VIEW agent_identities;
