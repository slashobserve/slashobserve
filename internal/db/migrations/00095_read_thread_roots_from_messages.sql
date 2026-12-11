-- +goose Up
UPDATE messages m
SET refs = m.refs || jsonb_build_object('resolution', jsonb_strip_nulls(jsonb_build_object('origin', t.resolved_origin, 'client', t.resolved_origin_client)))
FROM threads t
JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id
WHERE m.workspace_id = mp.workspace_id AND m.id = mp.message_id
  AND (t.resolved_origin IS NOT NULL OR t.resolved_origin_client IS NOT NULL);

CREATE VIEW thread_roots WITH (security_invoker = true) AS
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
        WHEN a.protocol = 'a2a' OR (a.id IS NULL AND g.agent_kind = 'a2a') THEN 'a2a'
        WHEN NOT a.builtin AND a.protocol = 'mcp' AND a.owner_id IS NULL THEN 'grant' END)::text AS agent_kind,
    COALESCE(a.grant_id, a.service_account_id, CASE WHEN a.protocol = 'a2a' THEN a.id WHEN a.id IS NULL THEN g.agent_id END)::uuid AS agent_id,
    COALESCE(m.agent_off, false)::boolean AS agent_off,
    (CASE WHEN m.refs #>> '{anchor,kind}' IS DISTINCT FROM 'answer'
        THEN NULLIF((m.refs -> 'anchor') - 'panel_id' - 'block_id' - 'annotation_id', '{}'::jsonb) END)::jsonb AS anchor,
    b.id AS block_id,
    mp.workspace_id
FROM thread_id_map mp
JOIN conversations v ON v.workspace_id = mp.workspace_id AND v.id = mp.conversation_id
LEFT JOIN messages m ON m.workspace_id = mp.workspace_id AND m.id = mp.message_id
LEFT JOIN observation_blocks b ON b.workspace_id = mp.workspace_id AND b.id = (m.refs #>> '{anchor,block_id}')::uuid
LEFT JOIN agents a ON a.workspace_id = mp.workspace_id AND a.id = CASE WHEN mp.message_id IS NULL THEN v.responder_id ELSE m.agent_id END
LEFT JOIN threads g ON g.workspace_id = mp.workspace_id AND g.id = mp.thread_id AND g.agent_kind = 'a2a'
LEFT JOIN LATERAL (
    SELECT min(x.created_at) AS first_at, max(x.created_at) AS last_at
    FROM messages x
    WHERE mp.message_id IS NULL AND x.workspace_id = mp.workspace_id AND x.conversation_id = mp.conversation_id AND x.thread_id IS NULL
      AND x.kind IN ('message', 'run') AND x.state = 'sent'
      AND NOT EXISTS (SELECT 1 FROM thread_id_map r WHERE r.workspace_id = x.workspace_id AND r.message_id = x.id)
) p ON true;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION conversation_mirror_problems() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    WITH broken (workspace_id, what) AS (
        SELECT m.workspace_id, 'messages of a shared conversation that no thread_messages row mirrors'
        FROM messages m
        JOIN conversations v ON v.workspace_id = m.workspace_id AND v.id = m.conversation_id
        WHERE v.visibility = 'shared' AND v.subject_kind <> 'agent' AND m.kind IN ('message', 'run') AND m.state = 'sent'
          AND NOT (v.subject_kind <> 'home' AND COALESCE(v.dashboard_id, v.observation_id, v.proposal_id, v.agent_id) IS NULL)
          AND NOT EXISTS (SELECT 1 FROM thread_messages tm WHERE tm.workspace_id = m.workspace_id AND tm.id = m.id)
        UNION ALL
        SELECT tm.workspace_id, 'thread_messages whose message has other mentions than their thread_mentions'
        FROM thread_messages tm
        JOIN messages m ON m.workspace_id = tm.workspace_id AND m.id = tm.id
        WHERE (SELECT count(*) FROM thread_mentions x WHERE x.workspace_id = tm.workspace_id AND x.message_id = tm.id)
            <> COALESCE(jsonb_array_length(m.refs -> 'mentions'), 0)
        UNION ALL
        SELECT t.workspace_id, 'threads whose root message differs in resolution or agent switch'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id AND mp.message_id IS NOT NULL
        JOIN messages m ON m.workspace_id = t.workspace_id AND m.id = mp.message_id
        WHERE (m.resolved_at IS NULL) <> (t.resolved_at IS NULL)
           OR m.resolved_at IS DISTINCT FROM t.resolved_at
           OR m.resolved_by_id IS DISTINCT FROM t.resolved_by_id
           OR m.agent_off <> t.agent_off
        UNION ALL
        SELECT tm.workspace_id, 'thread_messages whose run refusal differs from the run_refusal of their message'
        FROM thread_messages tm
        JOIN messages m ON m.workspace_id = tm.workspace_id AND m.id = tm.id
        WHERE tm.run_refusal_code IS DISTINCT FROM m.refs #>> '{run_refusal,code}'
        UNION ALL
        SELECT t.workspace_id, 'observation page threads that are resolved or keep an agent turned off'
        FROM threads t
        WHERE t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL AND (t.status <> 'open' OR t.agent_off)
        UNION ALL
        SELECT t.workspace_id, 'observation page threads whose following agent is not their conversation''s responder'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id AND mp.message_id IS NULL
        JOIN conversations v ON v.workspace_id = mp.workspace_id AND v.id = mp.conversation_id
        WHERE t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL
          AND ((v.responder_id IS NULL) <> (t.agent_kind IS NULL) OR v.responder_id <> (SELECT a.id FROM agents a WHERE a.workspace_id = t.workspace_id AND (
              (t.agent_kind = 'builtin' AND a.builtin AND a.owner_id IS NULL)
              OR (t.agent_kind = 'grant' AND a.grant_id = t.agent_id)
              OR (t.agent_kind = 'service_account' AND a.service_account_id = t.agent_id))))
        UNION ALL
        SELECT t.workspace_id, 'threads that read differently from their thread_roots row'
        FROM threads t
        JOIN thread_roots r ON r.workspace_id = t.workspace_id AND r.id = t.id
        WHERE r.dashboard_id IS DISTINCT FROM t.dashboard_id OR r.observation_id IS DISTINCT FROM t.observation_id
           OR r.proposal_id IS DISTINCT FROM t.proposal_id
           OR r.dashboard_version IS DISTINCT FROM t.dashboard_version
           OR r.panel_id IS DISTINCT FROM t.panel_id
           OR r.finding_id IS DISTINCT FROM t.finding_id
           OR r.annotation_id IS DISTINCT FROM t.annotation_id
           OR r.block_id IS DISTINCT FROM t.block_id
           OR r.anchor IS DISTINCT FROM t.anchor
           OR r.status <> t.status
           OR r.resolved_at IS DISTINCT FROM t.resolved_at
           OR r.resolved_by_kind IS DISTINCT FROM t.resolved_by_kind
           OR r.resolved_by_id IS DISTINCT FROM t.resolved_by_id
           OR r.resolved_by_name IS DISTINCT FROM t.resolved_by_name
           OR r.resolved_origin IS DISTINCT FROM t.resolved_origin
           OR r.resolved_origin_client IS DISTINCT FROM t.resolved_origin_client
           OR r.resolved_run_id IS DISTINCT FROM (SELECT n.id FROM runs n WHERE n.workspace_id = t.workspace_id AND n.id = t.resolved_run_id)
           OR r.resolved_by_version IS DISTINCT FROM t.resolved_by_version
           OR r.agent_off <> t.agent_off
           OR (r.agent_kind IS DISTINCT FROM t.agent_kind AND NOT ((r.agent_kind IS NULL OR (r.agent_kind = 'grant' AND r.agent_id IS NULL)) AND t.agent_kind IN ('grant', 'service_account')
               AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = t.workspace_id AND (a.grant_id = t.agent_id OR a.service_account_id = t.agent_id))))
           OR (r.agent_kind IN ('grant', 'service_account') AND r.agent_id IS NOT NULL AND r.agent_id IS DISTINCT FROM t.agent_id)
           OR (r.agent_kind = 'grant' AND r.agent_id IS NULL AND EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = t.workspace_id
               AND ((t.agent_kind = 'grant' AND a.grant_id = t.agent_id) OR (t.agent_kind = 'service_account' AND a.service_account_id = t.agent_id))))
        UNION ALL
        SELECT t.workspace_id, 'threads without a thread_id_map row'
        FROM threads t
        WHERE NOT EXISTS (SELECT 1 FROM thread_id_map mp WHERE mp.workspace_id = t.workspace_id AND mp.thread_id = t.id)
    )
    SELECT format('workspace %s holds %s %s', workspace_id, count(*), what)
    FROM broken
    GROUP BY workspace_id, what
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION conversation_mirror_problems() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    WITH broken (workspace_id, what) AS (
        SELECT m.workspace_id, 'messages of a shared conversation that no thread_messages row mirrors'
        FROM messages m
        JOIN conversations v ON v.workspace_id = m.workspace_id AND v.id = m.conversation_id
        WHERE v.visibility = 'shared' AND v.subject_kind <> 'agent' AND m.kind IN ('message', 'run') AND m.state = 'sent'
          AND NOT (v.subject_kind <> 'home' AND COALESCE(v.dashboard_id, v.observation_id, v.proposal_id, v.agent_id) IS NULL)
          AND NOT EXISTS (SELECT 1 FROM thread_messages tm WHERE tm.workspace_id = m.workspace_id AND tm.id = m.id)
        UNION ALL
        SELECT tm.workspace_id, 'thread_messages whose message has other mentions than their thread_mentions'
        FROM thread_messages tm
        JOIN messages m ON m.workspace_id = tm.workspace_id AND m.id = tm.id
        WHERE (SELECT count(*) FROM thread_mentions x WHERE x.workspace_id = tm.workspace_id AND x.message_id = tm.id)
            <> COALESCE(jsonb_array_length(m.refs -> 'mentions'), 0)
        UNION ALL
        SELECT t.workspace_id, 'threads whose root message differs in resolution or agent switch'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id AND mp.message_id IS NOT NULL
        JOIN messages m ON m.workspace_id = t.workspace_id AND m.id = mp.message_id
        WHERE (m.resolved_at IS NULL) <> (t.resolved_at IS NULL)
           OR m.resolved_at IS DISTINCT FROM t.resolved_at
           OR m.resolved_by_id IS DISTINCT FROM t.resolved_by_id
           OR m.agent_off <> t.agent_off
        UNION ALL
        SELECT tm.workspace_id, 'thread_messages whose run refusal differs from the run_refusal of their message'
        FROM thread_messages tm
        JOIN messages m ON m.workspace_id = tm.workspace_id AND m.id = tm.id
        WHERE tm.run_refusal_code IS DISTINCT FROM m.refs #>> '{run_refusal,code}'
        UNION ALL
        SELECT t.workspace_id, 'observation page threads that are resolved or keep an agent turned off'
        FROM threads t
        WHERE t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL AND (t.status <> 'open' OR t.agent_off)
        UNION ALL
        SELECT t.workspace_id, 'observation page threads whose following agent is not their conversation''s responder'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id AND mp.message_id IS NULL
        JOIN conversations v ON v.workspace_id = mp.workspace_id AND v.id = mp.conversation_id
        WHERE t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL
          AND ((v.responder_id IS NULL) <> (t.agent_kind IS NULL) OR v.responder_id <> (SELECT a.id FROM agents a WHERE a.workspace_id = t.workspace_id AND (
              (t.agent_kind = 'builtin' AND a.builtin AND a.owner_id IS NULL)
              OR (t.agent_kind = 'grant' AND a.grant_id = t.agent_id)
              OR (t.agent_kind = 'service_account' AND a.service_account_id = t.agent_id))))
        UNION ALL
        SELECT t.workspace_id, 'threads without a thread_id_map row'
        FROM threads t
        WHERE NOT EXISTS (SELECT 1 FROM thread_id_map mp WHERE mp.workspace_id = t.workspace_id AND mp.thread_id = t.id)
    )
    SELECT format('workspace %s holds %s %s', workspace_id, count(*), what)
    FROM broken
    GROUP BY workspace_id, what
$$;
-- +goose StatementEnd

DROP VIEW thread_roots;
UPDATE messages SET refs = refs - 'resolution' WHERE refs ? 'resolution';
