-- +goose Up
ALTER TABLE thread_mentions ADD COLUMN a2a_agent_id uuid;
ALTER TABLE thread_mentions
    ADD CONSTRAINT thread_mentions_a2a_agent_id_fkey FOREIGN KEY (workspace_id, a2a_agent_id) REFERENCES agents (workspace_id, id) ON DELETE CASCADE,
    DROP CONSTRAINT thread_mentions_one_check,
    ADD CONSTRAINT thread_mentions_one_check CHECK (num_nonnulls(user_id, agent, agent_grant_id, agent_service_account_id, a2a_agent_id) = 1);
CREATE UNIQUE INDEX thread_mentions_a2a_agent_key ON thread_mentions USING btree (message_id, a2a_agent_id) WHERE (a2a_agent_id IS NOT NULL);

ALTER TABLE threads
    DROP CONSTRAINT threads_agent_check,
    DROP CONSTRAINT threads_agent_kind_check,
    ADD CONSTRAINT threads_agent_check CHECK (((agent_kind IS NULL) AND (agent_id IS NULL)) OR ((agent_kind = 'builtin') AND (agent_id IS NULL)) OR ((agent_kind = ANY (ARRAY['grant', 'service_account', 'a2a'])) AND (agent_id IS NOT NULL))),
    ADD CONSTRAINT threads_agent_kind_check CHECK (agent_kind = ANY (ARRAY['builtin', 'grant', 'service_account', 'a2a']));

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
              OR (t.agent_kind = 'service_account' AND a.service_account_id = t.agent_id)
              OR (t.agent_kind = 'a2a' AND a.id = t.agent_id))))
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

UPDATE messages m SET refs = (m.refs - 'mentions') || COALESCE((SELECT jsonb_build_object('mentions', jsonb_agg(e.value ORDER BY e.ord))
    FROM jsonb_array_elements(m.refs -> 'mentions') WITH ORDINALITY e(value, ord)
    WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = m.workspace_id AND a.protocol = 'a2a' AND a.id::text = e.value ->> 'id')
    HAVING count(*) > 0), '{}'::jsonb)
WHERE EXISTS (SELECT 1 FROM thread_mentions x WHERE x.workspace_id = m.workspace_id AND x.message_id = m.id AND x.a2a_agent_id IS NOT NULL);
UPDATE conversations SET responder_id = NULL
WHERE id IN (SELECT mp.conversation_id FROM thread_id_map mp JOIN threads t ON t.id = mp.thread_id WHERE mp.message_id IS NULL AND t.agent_kind = 'a2a');

DELETE FROM thread_mentions WHERE a2a_agent_id IS NOT NULL;
DROP INDEX thread_mentions_a2a_agent_key;
ALTER TABLE thread_mentions
    DROP CONSTRAINT thread_mentions_one_check,
    DROP CONSTRAINT thread_mentions_a2a_agent_id_fkey,
    ADD CONSTRAINT thread_mentions_one_check CHECK (num_nonnulls(user_id, agent, agent_grant_id, agent_service_account_id) = 1);
ALTER TABLE thread_mentions DROP COLUMN a2a_agent_id;

UPDATE threads SET agent_kind = NULL, agent_id = NULL, agent_off = false WHERE agent_kind = 'a2a';
ALTER TABLE threads
    DROP CONSTRAINT threads_agent_check,
    DROP CONSTRAINT threads_agent_kind_check,
    ADD CONSTRAINT threads_agent_check CHECK (((agent_kind IS NULL) AND (agent_id IS NULL)) OR ((agent_kind = 'builtin') AND (agent_id IS NULL)) OR ((agent_kind = ANY (ARRAY['grant', 'service_account'])) AND (agent_id IS NOT NULL))),
    ADD CONSTRAINT threads_agent_kind_check CHECK (agent_kind = ANY (ARRAY['builtin', 'grant', 'service_account']));
