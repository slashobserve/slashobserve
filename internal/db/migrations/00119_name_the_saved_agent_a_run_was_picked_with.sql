-- +goose Up
CREATE OR REPLACE VIEW run_agents WITH (security_invoker = true) AS
SELECT r.id AS run_id, r.workspace_id, i.agent_id,
    coalesce(i.kind, r.agent_kind, 'builtin')::text AS kind,
    coalesce(i.name, r.agent_name, 'Observer')::text AS name,
    i.owner_kind, i.owner_id, i.folder_id
FROM runs r
LEFT JOIN agent_identities i ON i.agent_id = coalesce((r.input ->> 'agent_id')::uuid, r.agent_id);

-- +goose Down
CREATE OR REPLACE VIEW run_agents WITH (security_invoker = true) AS
SELECT r.id AS run_id, r.workspace_id, i.agent_id,
    coalesce(i.kind, r.agent_kind, 'builtin')::text AS kind,
    coalesce(i.name, r.agent_name, 'Observer')::text AS name,
    i.owner_kind, i.owner_id, i.folder_id
FROM runs r
LEFT JOIN agent_identities i ON i.agent_id = r.agent_id;
