-- +goose Up
ALTER TABLE conversations ADD COLUMN page_thread_id uuid, ADD COLUMN responder_ref jsonb;
ALTER TABLE messages ADD COLUMN legacy_thread_id uuid;
CREATE UNIQUE INDEX conversations_page_thread_key ON conversations USING btree (page_thread_id);

UPDATE conversations v
SET page_thread_id = p.thread_id,
    responder_ref = CASE WHEN t.agent_kind = 'a2a' THEN jsonb_build_object('kind', 'a2a', 'id', t.agent_id) END
FROM (
    SELECT DISTINCT ON (mp.workspace_id, mp.conversation_id) mp.workspace_id, mp.conversation_id, mp.thread_id
    FROM thread_id_map mp
    WHERE mp.message_id IS NULL
    ORDER BY mp.workspace_id, mp.conversation_id, mp.thread_id
) p
LEFT JOIN threads t ON t.workspace_id = p.workspace_id AND t.id = p.thread_id
WHERE v.workspace_id = p.workspace_id AND v.id = p.conversation_id;

UPDATE messages m
SET refs = m.refs || jsonb_build_object('agent', jsonb_build_object('kind', 'a2a', 'id', t.agent_id))
FROM threads t
JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id AND mp.message_id IS NOT NULL
WHERE t.agent_kind = 'a2a' AND m.workspace_id = mp.workspace_id AND m.id = mp.message_id;

UPDATE messages m
SET legacy_thread_id = mp.thread_id
FROM thread_id_map mp
JOIN conversations v ON v.workspace_id = mp.workspace_id AND v.id = mp.conversation_id
WHERE m.workspace_id = mp.workspace_id AND m.id = mp.message_id
  AND (mp.thread_id <> mp.message_id OR v.visibility = 'private' OR m.kind <> 'message');

CREATE VIEW thread_homes WITH (security_invoker = true) AS
SELECT COALESCE(m.legacy_thread_id, m.id) AS thread_id, m.conversation_id, m.id AS message_id, m.workspace_id
FROM messages m
JOIN conversations v ON v.workspace_id = m.workspace_id AND v.id = m.conversation_id
WHERE m.thread_id IS NULL AND (m.kind = 'message' OR m.legacy_thread_id IS NOT NULL) AND (
  (v.visibility = 'shared' AND v.subject_kind <> 'agent'
    AND NOT (v.subject_kind <> 'home' AND COALESCE(v.dashboard_id, v.observation_id, v.proposal_id) IS NULL)
    AND (v.observation_id IS NULL OR COALESCE((m.refs -> 'anchor') - 'block_id', '{}'::jsonb) <> '{}'::jsonb))
  OR (v.visibility = 'private' AND m.legacy_thread_id IS NOT NULL)
)
UNION ALL
SELECT v.page_thread_id, v.id, NULL::uuid, v.workspace_id
FROM conversations v
WHERE v.page_thread_id IS NOT NULL;

CREATE VIEW card_threads WITH (security_invoker = true) AS
SELECT h.message_id AS id, h.conversation_id, h.workspace_id
FROM thread_homes h
WHERE h.message_id IS NOT NULL;

-- +goose StatementBegin
DO $$
DECLARE
    disagreements integer;
    first_thread uuid;
BEGIN
    WITH mapped AS (
        SELECT workspace_id, thread_id, conversation_id, message_id FROM thread_id_map
    ), derived AS (
        SELECT workspace_id, thread_id, conversation_id, message_id FROM thread_homes
    ), differ AS (
        (SELECT * FROM mapped EXCEPT SELECT * FROM derived)
        UNION ALL
        (SELECT * FROM derived EXCEPT SELECT * FROM mapped)
    )
    SELECT count(*), min(thread_id::text)::uuid INTO disagreements, first_thread FROM differ;
    IF disagreements > 0 THEN
        RAISE EXCEPTION 'thread_homes disagrees with thread_id_map on % thread(s), first %: a message is a thread root under one and not the other', disagreements, first_thread;
    END IF;
END
$$;
-- +goose StatementEnd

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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION message_thread_id(message uuid, conversation uuid, root uuid) RETURNS uuid
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE WHEN root IS NOT NULL THEN COALESCE((SELECT x.legacy_thread_id FROM messages x WHERE x.id = root), root) ELSE COALESCE(
        (SELECT h.thread_id FROM thread_homes h WHERE h.message_id = message AND h.conversation_id = conversation),
        (SELECT v.page_thread_id FROM conversations v WHERE v.id = conversation)
    ) END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION thread_message_ids(thread uuid) RETURNS SETOF uuid
    LANGUAGE sql STABLE
    AS $$
    SELECT m.id FROM messages m WHERE m.thread_id = COALESCE((SELECT x.id FROM messages x WHERE x.legacy_thread_id = thread), thread)
    UNION ALL
    SELECT h.message_id FROM thread_homes h WHERE h.thread_id = thread AND h.message_id IS NOT NULL
    UNION ALL
    SELECT m.id FROM thread_homes h
    JOIN messages m ON m.workspace_id = h.workspace_id AND m.conversation_id = h.conversation_id AND m.thread_id IS NULL
    WHERE h.thread_id = thread AND h.message_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM thread_homes r WHERE r.message_id = m.id)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION thread_holds_message(thread uuid, message uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (
    SELECT 1 FROM thread_homes h
    JOIN messages m ON m.conversation_id = h.conversation_id
    WHERE h.thread_id = thread AND m.id = message AND (
      m.id = h.message_id OR m.thread_id = h.message_id
      OR (h.message_id IS NULL AND m.thread_id IS NULL AND NOT EXISTS (SELECT 1 FROM thread_homes r WHERE r.message_id = m.id))
    )
  )
$$;
-- +goose StatementEnd

CREATE OR REPLACE VIEW run_rows WITH (security_invoker = true) AS
SELECT r.id, r.workspace_id, r.dashboard_id,
    (SELECT x.thread_id FROM thread_homes x WHERE x.thread_id = (r.input ->> 'comment_id')::uuid)::uuid AS comment_id,
    (CASE r.state WHEN 'canceling' THEN 'running' WHEN 'canceled' THEN 'failed' ELSE r.state END)::text AS status,
    r.state,
    r.attempt AS attempts,
    COALESCE((SELECT sum((e.data ->> 'check_failures')::integer) FROM run_events e
        WHERE e.run_id = r.id AND e.kind = 'note' AND e.data ? 'check_failures'), 0)::integer AS check_failures,
    r.lease_until,
    (CASE WHEN r.state IN ('succeeded', 'failed', 'canceled') THEN v.ref_version END)::integer AS result_version,
    (CASE
        WHEN v.partial THEN 'partial_version'
        WHEN r.state <> 'succeeded' THEN 'none'
        WHEN f.id IS NOT NULL THEN 'observation'
        WHEN v.ref_version IS NOT NULL THEN 'version'
        WHEN s.body IS NOT NULL THEN 'suggestion'
        WHEN p.ref_id IS NOT NULL THEN 'proposal'
        ELSE 'none'
    END)::text AS result_kind,
    (CASE WHEN v.partial THEN v.saved_at END)::timestamptz AS build_saved_at,
    (CASE
        WHEN f.id IS NOT NULL THEN 'finding'
        WHEN v.ref_version IS NOT NULL AND NOT v.partial THEN 'version'
        WHEN p.ref_id IS NOT NULL THEN 'proposal'
    END)::text AS committed_kind,
    (CASE WHEN NOT v.partial THEN v.ref_version END)::integer AS committed_version,
    (CASE WHEN NOT v.partial THEN v.ref_id END)::uuid AS committed_dashboard_id,
    r.error, r.failure_code, r.requested_by_kind, r.requested_by_id, r.requested_by_name,
    COALESCE(CASE WHEN t.author_kind = r.requested_by_kind AND t.author_id = r.requested_by_id THEN t.author_email END,
        (SELECT u.email FROM users u WHERE r.requested_by_kind = 'user' AND u.id = r.requested_by_id))::text AS requested_by_email,
    r.created_at, r.started_at, r.finished_at,
    r.usage AS run_usage,
    (d.body -> 'draft')::jsonb AS draft,
    (s.body -> 'suggestion')::jsonb AS suggestion,
    r.cancel_requested_at,
    (c.by ->> 'kind')::text AS canceled_by_kind,
    (c.by ->> 'id')::uuid AS canceled_by_id,
    (c.by ->> 'name')::text AS canceled_by_name,
    r.conclude_requested_at, r.continues_id,
    (CASE WHEN r.input ? 'retry' THEN r.rerun_of END)::uuid AS retries_id,
    (CASE
        WHEN r.rerun_of IS NULL THEN NULL
        WHEN NOT r.input ? 'retry' THEN r.rerun_of
        ELSE (
            WITH RECURSIVE up (rerun_of, retry, depth) AS (
                SELECT x.rerun_of, x.input ? 'retry', 1 FROM runs x WHERE x.id = r.rerun_of
                UNION ALL
                SELECT x.rerun_of, x.input ? 'retry', up.depth + 1 FROM up JOIN runs x ON x.id = up.rerun_of WHERE up.retry AND up.depth < 100
            )
            SELECT up.rerun_of FROM up WHERE NOT up.retry ORDER BY up.depth LIMIT 1)
    END)::uuid AS rerun_of,
    (SELECT x.id FROM run_answers x WHERE x.run_id = r.applies_run_id)::uuid AS applies_finding_id,
    r.title,
    pin.pinned_at,
    archive.archived_at,
    (CASE r.origin
        WHEN 'mention' THEN 'mention'
        WHEN 'agent' THEN COALESCE((SELECT CASE fr.trigger_kind WHEN 'schedule' THEN 'schedule' WHEN 'event' THEN 'event' WHEN 'rule' THEN 'rule' WHEN 'webhook' THEN 'webhook' END
            FROM agent_trigger_firings fr WHERE fr.run_id = r.id ORDER BY fr.fired_at DESC, fr.id LIMIT 1), 'person')
        ELSE 'person'
    END)::text AS trigger,
    (CASE WHEN a.grant_id IS NOT NULL THEN 'grant' WHEN a.service_account_id IS NOT NULL THEN 'service_account' WHEN a.protocol = 'a2a' THEN 'a2a' ELSE 'builtin' END)::text AS assigned_kind,
    COALESCE(a.grant_id, a.service_account_id, CASE WHEN a.protocol = 'a2a' THEN a.id END)::uuid AS assigned_id,
    r.claim_epoch,
    b.ref_id AS observation_id,
    (SELECT x.id FROM messages x WHERE x.id = (r.input ->> 'thread_message_id')::uuid AND x.kind IN ('message', 'run') AND message_thread_id(x.id, x.conversation_id, x.thread_id) IS NOT NULL)::uuid AS thread_message_id,
    (r.input ->> 'thread_context')::text AS thread_context,
    (CASE WHEN r.input ? 'thread_message_id' THEN (SELECT min(m.created_at) FROM messages m WHERE m.run_id = r.id AND m.kind = 'run' AND message_thread_id(m.id, m.conversation_id, m.thread_id) IS NOT NULL) END)::timestamptz AS thread_replied_at,
    (CASE WHEN r.input ? 'thread_message_id' THEN (SELECT min(e.at) FROM run_events e
        WHERE e.run_id = r.id AND e.kind = 'note' AND e.data ->> 'thread_reply' = 'abandoned') END)::timestamptz AS thread_reply_abandoned_at,
    (CASE WHEN cv.visibility = 'private' THEN r.conversation_id END)::uuid AS chat_id,
    (CASE WHEN cv.visibility = 'private' AND t.author_kind = r.requested_by_kind AND t.author_id = r.requested_by_id THEN t.client_id END)::uuid AS client_id,
    r.intent,
    (CASE WHEN r.kind IN ('ask', 'investigate') THEN 'investigate' ELSE 'build' END)::text AS kind,
    (r.kind = 'investigate')::boolean AS investigation,
    r.read_restricted, r.model, r.effort,
    r.input,
    COALESCE(r.input ->> 'prompt', t.body, '')::text AS prompt,
    r.conversation_id, r.message_id, r.agent_id, r.applies_run_id,
    r.kind AS run_kind,
    r.origin AS run_origin,
    (SELECT x.id FROM observations x WHERE x.id = (r.input ->> 'subject_observation_id')::uuid)::uuid AS subject_observation_id,
    (r.input ->> 'base_version')::integer AS base_version,
    (r.input -> 'anchor')::jsonb AS anchor,
    (f.id IS NOT NULL)::boolean AS has_finding,
    r.thread_id
FROM runs r
LEFT JOIN conversations cv ON cv.id = r.conversation_id
LEFT JOIN messages t ON t.id = r.message_id
LEFT JOIN agents a ON a.id = r.agent_id
LEFT JOIN person_state pin ON r.requested_by_kind = 'user' AND pin.user_id = r.requested_by_id AND pin.kind = 'pin' AND pin.target_kind = 'run' AND pin.target_id = r.id
LEFT JOIN person_state archive ON r.requested_by_kind = 'user' AND archive.user_id = r.requested_by_id AND archive.kind = 'archive' AND archive.target_kind = 'run' AND archive.target_id = r.id
LEFT JOIN LATERAL (SELECT x.id FROM run_answers x WHERE x.run_id = r.id) f ON true
LEFT JOIN LATERAL (
    SELECT o.ref_id, o.ref_version, COALESCE((o.body ->> 'partial')::boolean, false) AS partial,
        COALESCE((o.body ->> 'saved_at')::timestamptz, o.created_at) AS saved_at
    FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' ORDER BY o.seq DESC LIMIT 1
) v ON true
LEFT JOIN LATERAL (SELECT o.ref_id FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'proposal' AND o.ref_kind = 'proposal' ORDER BY o.seq DESC LIMIT 1) p ON true
LEFT JOIN LATERAL (SELECT o.body FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'proposal' AND o.ref_kind = 'dashboard' ORDER BY o.seq DESC LIMIT 1) s ON true
LEFT JOIN LATERAL (SELECT o.body FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'draft') d ON true
LEFT JOIN LATERAL (SELECT o.ref_id FROM run_outputs o JOIN observations x ON x.id = o.ref_id WHERE o.run_id = r.id AND o.kind = 'block' ORDER BY o.seq LIMIT 1) b ON true
LEFT JOIN LATERAL (
    SELECT e.data -> 'by' AS by FROM run_events e
    WHERE r.cancel_requested_at IS NOT NULL AND e.run_id = r.id AND e.kind = 'state' AND e.data ? 'by'
    ORDER BY e.seq LIMIT 1
) c ON true;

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
CREATE OR REPLACE FUNCTION message_thread_id(message uuid, conversation uuid, root uuid) RETURNS uuid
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
CREATE OR REPLACE FUNCTION thread_message_ids(thread uuid) RETURNS SETOF uuid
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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION thread_holds_message(thread uuid, message uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (
    SELECT 1 FROM thread_id_map mp
    JOIN messages m ON m.conversation_id = mp.conversation_id
    WHERE mp.thread_id = thread AND m.id = message AND (
      m.id = mp.message_id OR m.thread_id = mp.message_id
      OR (mp.message_id IS NULL AND m.thread_id IS NULL AND NOT EXISTS (SELECT 1 FROM thread_id_map r WHERE r.message_id = m.id))
    )
  )
$$;
-- +goose StatementEnd

CREATE OR REPLACE VIEW run_rows WITH (security_invoker = true) AS
SELECT r.id, r.workspace_id, r.dashboard_id,
    (SELECT x.id FROM threads x WHERE x.id = (r.input ->> 'comment_id')::uuid)::uuid AS comment_id,
    (CASE r.state WHEN 'canceling' THEN 'running' WHEN 'canceled' THEN 'failed' ELSE r.state END)::text AS status,
    r.state,
    r.attempt AS attempts,
    COALESCE((SELECT sum((e.data ->> 'check_failures')::integer) FROM run_events e
        WHERE e.run_id = r.id AND e.kind = 'note' AND e.data ? 'check_failures'), 0)::integer AS check_failures,
    r.lease_until,
    (CASE WHEN r.state IN ('succeeded', 'failed', 'canceled') THEN v.ref_version END)::integer AS result_version,
    (CASE
        WHEN v.partial THEN 'partial_version'
        WHEN r.state <> 'succeeded' THEN 'none'
        WHEN f.id IS NOT NULL THEN 'observation'
        WHEN v.ref_version IS NOT NULL THEN 'version'
        WHEN s.body IS NOT NULL THEN 'suggestion'
        WHEN p.ref_id IS NOT NULL THEN 'proposal'
        ELSE 'none'
    END)::text AS result_kind,
    (CASE WHEN v.partial THEN v.saved_at END)::timestamptz AS build_saved_at,
    (CASE
        WHEN f.id IS NOT NULL THEN 'finding'
        WHEN v.ref_version IS NOT NULL AND NOT v.partial THEN 'version'
        WHEN p.ref_id IS NOT NULL THEN 'proposal'
    END)::text AS committed_kind,
    (CASE WHEN NOT v.partial THEN v.ref_version END)::integer AS committed_version,
    (CASE WHEN NOT v.partial THEN v.ref_id END)::uuid AS committed_dashboard_id,
    r.error, r.failure_code, r.requested_by_kind, r.requested_by_id, r.requested_by_name,
    COALESCE(CASE WHEN t.author_kind = r.requested_by_kind AND t.author_id = r.requested_by_id THEN t.author_email END,
        (SELECT u.email FROM users u WHERE r.requested_by_kind = 'user' AND u.id = r.requested_by_id))::text AS requested_by_email,
    r.created_at, r.started_at, r.finished_at,
    r.usage AS run_usage,
    (d.body -> 'draft')::jsonb AS draft,
    (s.body -> 'suggestion')::jsonb AS suggestion,
    r.cancel_requested_at,
    (c.by ->> 'kind')::text AS canceled_by_kind,
    (c.by ->> 'id')::uuid AS canceled_by_id,
    (c.by ->> 'name')::text AS canceled_by_name,
    r.conclude_requested_at, r.continues_id,
    (CASE WHEN r.input ? 'retry' THEN r.rerun_of END)::uuid AS retries_id,
    (CASE
        WHEN r.rerun_of IS NULL THEN NULL
        WHEN NOT r.input ? 'retry' THEN r.rerun_of
        ELSE (
            WITH RECURSIVE up (rerun_of, retry, depth) AS (
                SELECT x.rerun_of, x.input ? 'retry', 1 FROM runs x WHERE x.id = r.rerun_of
                UNION ALL
                SELECT x.rerun_of, x.input ? 'retry', up.depth + 1 FROM up JOIN runs x ON x.id = up.rerun_of WHERE up.retry AND up.depth < 100
            )
            SELECT up.rerun_of FROM up WHERE NOT up.retry ORDER BY up.depth LIMIT 1)
    END)::uuid AS rerun_of,
    (SELECT x.id FROM run_answers x WHERE x.run_id = r.applies_run_id)::uuid AS applies_finding_id,
    r.title,
    pin.pinned_at,
    archive.archived_at,
    (CASE r.origin
        WHEN 'mention' THEN 'mention'
        WHEN 'agent' THEN COALESCE((SELECT CASE fr.trigger_kind WHEN 'schedule' THEN 'schedule' WHEN 'event' THEN 'event' WHEN 'rule' THEN 'rule' WHEN 'webhook' THEN 'webhook' END
            FROM agent_trigger_firings fr WHERE fr.run_id = r.id ORDER BY fr.fired_at DESC, fr.id LIMIT 1), 'person')
        ELSE 'person'
    END)::text AS trigger,
    (CASE WHEN a.grant_id IS NOT NULL THEN 'grant' WHEN a.service_account_id IS NOT NULL THEN 'service_account' WHEN a.protocol = 'a2a' THEN 'a2a' ELSE 'builtin' END)::text AS assigned_kind,
    COALESCE(a.grant_id, a.service_account_id, CASE WHEN a.protocol = 'a2a' THEN a.id END)::uuid AS assigned_id,
    r.claim_epoch,
    b.ref_id AS observation_id,
    (SELECT x.id FROM thread_messages x WHERE x.id = (r.input ->> 'thread_message_id')::uuid)::uuid AS thread_message_id,
    (r.input ->> 'thread_context')::text AS thread_context,
    (CASE WHEN r.input ? 'thread_message_id' THEN (SELECT min(m.created_at) FROM thread_messages m WHERE m.run_id = r.id) END)::timestamptz AS thread_replied_at,
    (CASE WHEN r.input ? 'thread_message_id' THEN (SELECT min(e.at) FROM run_events e
        WHERE e.run_id = r.id AND e.kind = 'note' AND e.data ->> 'thread_reply' = 'abandoned') END)::timestamptz AS thread_reply_abandoned_at,
    (CASE WHEN cv.visibility = 'private' THEN r.conversation_id END)::uuid AS chat_id,
    (CASE WHEN cv.visibility = 'private' AND t.author_kind = r.requested_by_kind AND t.author_id = r.requested_by_id THEN t.client_id END)::uuid AS client_id,
    r.intent,
    (CASE WHEN r.kind IN ('ask', 'investigate') THEN 'investigate' ELSE 'build' END)::text AS kind,
    (r.kind = 'investigate')::boolean AS investigation,
    r.read_restricted, r.model, r.effort,
    r.input,
    COALESCE(r.input ->> 'prompt', t.body, '')::text AS prompt,
    r.conversation_id, r.message_id, r.agent_id, r.applies_run_id,
    r.kind AS run_kind,
    r.origin AS run_origin,
    (SELECT x.id FROM observations x WHERE x.id = (r.input ->> 'subject_observation_id')::uuid)::uuid AS subject_observation_id,
    (r.input ->> 'base_version')::integer AS base_version,
    (r.input -> 'anchor')::jsonb AS anchor,
    (f.id IS NOT NULL)::boolean AS has_finding,
    r.thread_id
FROM runs r
LEFT JOIN conversations cv ON cv.id = r.conversation_id
LEFT JOIN messages t ON t.id = r.message_id
LEFT JOIN agents a ON a.id = r.agent_id
LEFT JOIN person_state pin ON r.requested_by_kind = 'user' AND pin.user_id = r.requested_by_id AND pin.kind = 'pin' AND pin.target_kind = 'run' AND pin.target_id = r.id
LEFT JOIN person_state archive ON r.requested_by_kind = 'user' AND archive.user_id = r.requested_by_id AND archive.kind = 'archive' AND archive.target_kind = 'run' AND archive.target_id = r.id
LEFT JOIN LATERAL (SELECT x.id FROM run_answers x WHERE x.run_id = r.id) f ON true
LEFT JOIN LATERAL (
    SELECT o.ref_id, o.ref_version, COALESCE((o.body ->> 'partial')::boolean, false) AS partial,
        COALESCE((o.body ->> 'saved_at')::timestamptz, o.created_at) AS saved_at
    FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' ORDER BY o.seq DESC LIMIT 1
) v ON true
LEFT JOIN LATERAL (SELECT o.ref_id FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'proposal' AND o.ref_kind = 'proposal' ORDER BY o.seq DESC LIMIT 1) p ON true
LEFT JOIN LATERAL (SELECT o.body FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'proposal' AND o.ref_kind = 'dashboard' ORDER BY o.seq DESC LIMIT 1) s ON true
LEFT JOIN LATERAL (SELECT o.body FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'draft') d ON true
LEFT JOIN LATERAL (SELECT o.ref_id FROM run_outputs o JOIN observations x ON x.id = o.ref_id WHERE o.run_id = r.id AND o.kind = 'block' ORDER BY o.seq LIMIT 1) b ON true
LEFT JOIN LATERAL (
    SELECT e.data -> 'by' AS by FROM run_events e
    WHERE r.cancel_requested_at IS NOT NULL AND e.run_id = r.id AND e.kind = 'state' AND e.data ? 'by'
    ORDER BY e.seq LIMIT 1
) c ON true;

DROP VIEW card_threads;
DROP VIEW thread_homes;
ALTER TABLE messages DROP COLUMN legacy_thread_id;
UPDATE messages SET refs = refs - 'agent' WHERE refs ? 'agent';
DROP INDEX conversations_page_thread_key;
ALTER TABLE conversations DROP COLUMN page_thread_id, DROP COLUMN responder_ref;
