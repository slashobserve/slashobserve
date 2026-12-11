-- +goose Up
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
    (CASE WHEN r.applies_run_id IS NOT NULL THEN COALESCE(
        (SELECT x.id FROM findings x WHERE x.agent_request_id = r.applies_run_id ORDER BY x.created_at, x.id LIMIT 1),
        (SELECT x.id FROM findings x WHERE x.id = r.applies_run_id AND x.agent_request_id IS NULL)) END)::uuid AS applies_finding_id,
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
LEFT JOIN LATERAL (
    SELECT COALESCE(
        (SELECT x.id FROM findings x WHERE x.agent_request_id = r.id ORDER BY x.created_at, x.id LIMIT 1),
        (SELECT x.id FROM findings x WHERE x.id = r.id AND x.agent_request_id IS NULL)) AS id
) f ON true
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
    (CASE WHEN r.applies_run_id IS NOT NULL THEN COALESCE(
        (SELECT x.id FROM findings x WHERE x.agent_request_id = r.applies_run_id ORDER BY x.created_at, x.id LIMIT 1),
        (SELECT x.id FROM findings x WHERE x.id = r.applies_run_id AND x.agent_request_id IS NULL)) END)::uuid AS applies_finding_id,
    r.title,
    pin.pinned_at,
    archive.archived_at,
    (CASE r.origin
        WHEN 'mention' THEN 'mention'
        WHEN 'agent' THEN COALESCE((SELECT CASE fr.trigger_kind WHEN 'schedule' THEN 'schedule' WHEN 'event' THEN 'event' WHEN 'rule' THEN 'rule' WHEN 'webhook' THEN 'webhook' END
            FROM agent_trigger_firings fr WHERE fr.run_id = r.id ORDER BY fr.fired_at DESC, fr.id LIMIT 1), 'person')
        ELSE 'person'
    END)::text AS trigger,
    (CASE WHEN a.grant_id IS NOT NULL THEN 'grant' WHEN a.service_account_id IS NOT NULL THEN 'service_account' ELSE 'builtin' END)::text AS assigned_kind,
    COALESCE(a.grant_id, a.service_account_id)::uuid AS assigned_id,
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
LEFT JOIN LATERAL (
    SELECT COALESCE(
        (SELECT x.id FROM findings x WHERE x.agent_request_id = r.id ORDER BY x.created_at, x.id LIMIT 1),
        (SELECT x.id FROM findings x WHERE x.id = r.id AND x.agent_request_id IS NULL)) AS id
) f ON true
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
