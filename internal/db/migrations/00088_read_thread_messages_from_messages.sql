-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION message_thread_id(message uuid, conversation uuid, root uuid) RETURNS uuid
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE WHEN root IS NOT NULL THEN root ELSE (
        SELECT mp.thread_id FROM thread_id_map mp
        WHERE mp.conversation_id = conversation
          AND (mp.message_id = message OR (mp.message_id IS NULL AND NOT EXISTS (SELECT 1 FROM thread_id_map r WHERE r.message_id = message)))
        ORDER BY mp.message_id IS NULL
        LIMIT 1
    ) END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION thread_message_ids(thread uuid) RETURNS SETOF uuid
    LANGUAGE sql STABLE
    AS $$
    SELECT m.id FROM messages m WHERE m.thread_id = thread
    UNION ALL
    SELECT m.id FROM thread_id_map mp
    JOIN messages m ON m.id = mp.message_id AND m.conversation_id = mp.conversation_id AND m.thread_id IS NULL
    WHERE mp.thread_id = thread
    UNION ALL
    SELECT m.id FROM thread_id_map mp
    JOIN messages m ON m.workspace_id = mp.workspace_id AND m.conversation_id = mp.conversation_id AND m.thread_id IS NULL
    WHERE mp.thread_id = thread AND mp.message_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM thread_id_map r WHERE r.message_id = m.id)
$$;
-- +goose StatementEnd

INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, grant_id, service_account_id, created_at, updated_at)
WITH candidates AS (
    SELECT DISTINCT g.workspace_id, g.id AS grant_id, NULL::uuid AS service_account_id, coalesce(c.name, 'Connected agent') AS base, g.created_at
    FROM thread_mentions x
    JOIN oauth_grants g ON g.workspace_id = x.workspace_id AND g.id = x.agent_grant_id
    LEFT JOIN oauth_clients c ON c.id = g.client_id
    WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = g.workspace_id AND a.grant_id = g.id)
    UNION
    SELECT DISTINCT s.workspace_id, NULL::uuid, s.id, s.name, s.created_at
    FROM thread_mentions x
    JOIN service_accounts s ON s.workspace_id = x.workspace_id AND s.id = x.agent_service_account_id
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

UPDATE messages m SET refs = (m.refs - 'mentions') || (SELECT jsonb_build_object('mentions', jsonb_agg(
    CASE WHEN x.user_id IS NOT NULL THEN jsonb_build_object('kind', 'user', 'id', x.user_id, 'name', x.name)
    ELSE jsonb_strip_nulls(jsonb_build_object('kind', 'agent', 'name', x.name, 'id', (SELECT a.id FROM agents a WHERE a.workspace_id = x.workspace_id AND (
        (x.agent IS NOT NULL AND a.builtin AND a.owner_id IS NULL) OR a.grant_id = x.agent_grant_id OR a.service_account_id = x.agent_service_account_id))))
    END ORDER BY x.name, x.user_id))
  FROM thread_mentions x WHERE x.workspace_id = m.workspace_id AND x.message_id = m.id)
WHERE EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(m.refs -> 'mentions', '[]'::jsonb)) e(mention)
              WHERE e.mention ->> 'kind' = 'agent' AND NOT e.mention ? 'id')
  AND EXISTS (SELECT 1 FROM thread_mentions x WHERE x.workspace_id = m.workspace_id AND x.message_id = m.id);

-- +goose Down
DROP FUNCTION thread_message_ids(uuid);
DROP FUNCTION message_thread_id(uuid, uuid, uuid);
