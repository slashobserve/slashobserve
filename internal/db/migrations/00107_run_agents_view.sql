-- +goose Up
CREATE VIEW run_agents WITH (security_invoker = true) AS
SELECT r.id AS run_id, r.workspace_id,
    (CASE
        WHEN a.protocol = 'a2a' THEN 'a2a'
        WHEN a.grant_id IS NOT NULL THEN 'mcp'
        WHEN a.service_account_id IS NOT NULL THEN 'service_account'
        WHEN a.owner_id IS NOT NULL THEN 'saved'
        WHEN a.builtin OR a.id IS NULL THEN 'builtin'
        ELSE 'mcp'
    END)::text AS kind,
    (CASE WHEN a.id IS NULL OR (a.builtin AND a.owner_id IS NULL) THEN 'Observer' ELSE a.name END)::text AS name
FROM runs r
LEFT JOIN agents a ON a.id = r.agent_id;

-- +goose Down
DROP VIEW run_agents;
