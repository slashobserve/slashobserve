-- +goose Up
CREATE OR REPLACE VIEW thread_roots WITH (security_invoker = true) AS
SELECT mp.thread_id AS id,
    (CASE WHEN m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer' THEN m.dashboard_id END)::uuid AS dashboard_id,
    m.dashboard_version,
    (m.refs #>> '{anchor,panel_id}')::text AS panel_id,
    (CASE WHEN m.refs #>> '{anchor,kind}' = 'answer' THEN m.refs #>> '{anchor,finding_id}' END)::uuid AS finding_id,
    (CASE WHEN m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer' THEN m.refs #>> '{anchor,annotation_id}' END)::uuid AS annotation_id,
    (CASE WHEN m.resolved_at IS NULL THEN 'open' ELSE 'resolved' END)::text AS status,
    m.resolved_at,
    m.resolved_by_kind,
    m.resolved_by_id,
    m.resolved_by_name,
    (m.refs #>> '{resolution,origin}')::text AS resolved_origin,
    (m.refs #>> '{resolution,client}')::text AS resolved_origin_client,
    m.resolved_run_id,
    m.resolved_by_version,
    COALESCE(m.created_at, p.first_at, v.created_at)::timestamptz AS created_at,
    (CASE WHEN m.id IS NULL THEN COALESCE(p.last_at, v.created_at)
        ELSE greatest(m.created_at, m.resolved_at, m.last_reply_at) END)::timestamptz AS updated_at,
    (CASE WHEN m.dashboard_id IS NULL AND m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer' AND m.refs #>> '{anchor,annotation_id}' IS NULL THEN v.observation_id END)::uuid AS observation_id,
    (CASE WHEN m.dashboard_id IS NULL AND m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer' AND m.refs #>> '{anchor,annotation_id}' IS NULL THEN v.proposal_id END)::uuid AS proposal_id,
    (CASE WHEN a.builtin AND a.owner_id IS NULL THEN 'builtin' WHEN a.grant_id IS NOT NULL THEN 'grant' WHEN a.service_account_id IS NOT NULL THEN 'service_account'
        WHEN a.protocol = 'a2a' OR (a.id IS NULL AND g.ref ->> 'kind' = 'a2a') THEN 'a2a'
        WHEN a.owner_id IS NOT NULL THEN 'saved'
        WHEN NOT a.builtin AND a.protocol = 'mcp' AND a.owner_id IS NULL THEN 'grant' END)::text AS agent_kind,
    COALESCE(a.grant_id, a.service_account_id, CASE WHEN a.protocol = 'a2a' OR a.owner_id IS NOT NULL THEN a.id WHEN a.id IS NULL AND g.ref ->> 'kind' = 'a2a' THEN (g.ref ->> 'id')::uuid END)::uuid AS agent_id,
    COALESCE(m.agent_off, false)::boolean AS agent_off,
    (CASE WHEN m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer'
        THEN NULLIF((m.refs -> 'anchor') - 'panel_id' - 'block_id' - 'annotation_id', '{}'::jsonb) END)::jsonb AS anchor,
    b.id AS block_id,
    mp.workspace_id
FROM thread_homes mp
JOIN conversations v ON v.workspace_id = mp.workspace_id AND v.id = mp.conversation_id
LEFT JOIN messages m ON m.workspace_id = mp.workspace_id AND m.id = mp.message_id
LEFT JOIN observation_blocks b ON b.workspace_id = mp.workspace_id AND b.id = (m.refs #>> '{anchor,block_id}')::uuid
LEFT JOIN agents a ON a.workspace_id = mp.workspace_id AND a.id = CASE WHEN mp.message_id IS NULL THEN v.responder_id ELSE m.agent_id END
CROSS JOIN LATERAL (SELECT CASE WHEN mp.message_id IS NULL THEN v.responder_ref ELSE m.refs -> 'agent' END AS ref) g
LEFT JOIN LATERAL (
    SELECT min(x.created_at) AS first_at, max(x.created_at) AS last_at
    FROM messages x
    WHERE mp.message_id IS NULL AND x.workspace_id = mp.workspace_id AND x.conversation_id = mp.conversation_id AND x.thread_id IS NULL
      AND x.kind IN ('message', 'run') AND x.state = 'sent'
      AND NOT EXISTS (SELECT 1 FROM thread_homes r WHERE r.workspace_id = x.workspace_id AND r.message_id = x.id)
) p ON true;

-- +goose Down
CREATE OR REPLACE VIEW thread_roots WITH (security_invoker = true) AS
SELECT mp.thread_id AS id,
    (CASE WHEN m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer' THEN m.dashboard_id END)::uuid AS dashboard_id,
    m.dashboard_version,
    (m.refs #>> '{anchor,panel_id}')::text AS panel_id,
    (CASE WHEN m.refs #>> '{anchor,kind}' = 'answer' THEN m.refs #>> '{anchor,finding_id}' END)::uuid AS finding_id,
    (CASE WHEN m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer' THEN m.refs #>> '{anchor,annotation_id}' END)::uuid AS annotation_id,
    (CASE WHEN m.resolved_at IS NULL THEN 'open' ELSE 'resolved' END)::text AS status,
    m.resolved_at,
    m.resolved_by_kind,
    m.resolved_by_id,
    m.resolved_by_name,
    (m.refs #>> '{resolution,origin}')::text AS resolved_origin,
    (m.refs #>> '{resolution,client}')::text AS resolved_origin_client,
    m.resolved_run_id,
    m.resolved_by_version,
    COALESCE(m.created_at, p.first_at, v.created_at)::timestamptz AS created_at,
    (CASE WHEN m.id IS NULL THEN COALESCE(p.last_at, v.created_at)
        ELSE greatest(m.created_at, m.resolved_at, m.last_reply_at) END)::timestamptz AS updated_at,
    (CASE WHEN m.dashboard_id IS NULL AND m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer' AND m.refs #>> '{anchor,annotation_id}' IS NULL THEN v.observation_id END)::uuid AS observation_id,
    (CASE WHEN m.dashboard_id IS NULL AND m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer' AND m.refs #>> '{anchor,annotation_id}' IS NULL THEN v.proposal_id END)::uuid AS proposal_id,
    (CASE WHEN a.builtin AND a.owner_id IS NULL THEN 'builtin' WHEN a.grant_id IS NOT NULL THEN 'grant' WHEN a.service_account_id IS NOT NULL THEN 'service_account'
        WHEN a.protocol = 'a2a' OR (a.id IS NULL AND g.ref ->> 'kind' = 'a2a') THEN 'a2a'
        WHEN NOT a.builtin AND a.protocol = 'mcp' AND a.owner_id IS NULL THEN 'grant' END)::text AS agent_kind,
    COALESCE(a.grant_id, a.service_account_id, CASE WHEN a.protocol = 'a2a' THEN a.id WHEN a.id IS NULL AND g.ref ->> 'kind' = 'a2a' THEN (g.ref ->> 'id')::uuid END)::uuid AS agent_id,
    COALESCE(m.agent_off, false)::boolean AS agent_off,
    (CASE WHEN m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer'
        THEN NULLIF((m.refs -> 'anchor') - 'panel_id' - 'block_id' - 'annotation_id', '{}'::jsonb) END)::jsonb AS anchor,
    b.id AS block_id,
    mp.workspace_id
FROM thread_homes mp
JOIN conversations v ON v.workspace_id = mp.workspace_id AND v.id = mp.conversation_id
LEFT JOIN messages m ON m.workspace_id = mp.workspace_id AND m.id = mp.message_id
LEFT JOIN observation_blocks b ON b.workspace_id = mp.workspace_id AND b.id = (m.refs #>> '{anchor,block_id}')::uuid
LEFT JOIN agents a ON a.workspace_id = mp.workspace_id AND a.id = CASE WHEN mp.message_id IS NULL THEN v.responder_id ELSE m.agent_id END
CROSS JOIN LATERAL (SELECT CASE WHEN mp.message_id IS NULL THEN v.responder_ref ELSE m.refs -> 'agent' END AS ref) g
LEFT JOIN LATERAL (
    SELECT min(x.created_at) AS first_at, max(x.created_at) AS last_at
    FROM messages x
    WHERE mp.message_id IS NULL AND x.workspace_id = mp.workspace_id AND x.conversation_id = mp.conversation_id AND x.thread_id IS NULL
      AND x.kind IN ('message', 'run') AND x.state = 'sent'
      AND NOT EXISTS (SELECT 1 FROM thread_homes r WHERE r.workspace_id = x.workspace_id AND r.message_id = x.id)
) p ON true;
