-- +goose Up
UPDATE runs r
SET thread_id = COALESCE(m.thread_id, m.id)
FROM messages m
WHERE r.thread_id IS NULL AND m.workspace_id = r.workspace_id AND m.conversation_id = r.conversation_id AND m.id = r.message_id
    AND (m.thread_id IS NOT NULL OR m.kind IN ('wake', 'system') OR (r.origin = 'mention' AND m.id <> r.id));

ALTER TABLE runs ADD CONSTRAINT runs_thread_id_fkey FOREIGN KEY (workspace_id, conversation_id, thread_id) REFERENCES messages (workspace_id, conversation_id, id) ON DELETE SET NULL (thread_id);
ALTER TABLE runs ADD CONSTRAINT runs_thread_requires_conversation_check CHECK (thread_id IS NULL OR conversation_id IS NOT NULL);

-- +goose StatementBegin
CREATE FUNCTION runs_clear_thread_of_deleted_conversation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    UPDATE runs SET thread_id = NULL
    WHERE workspace_id = OLD.workspace_id AND conversation_id = OLD.id AND thread_id IS NOT NULL;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER runs_clear_thread_before_conversation_delete BEFORE DELETE ON conversations
    FOR EACH ROW EXECUTE FUNCTION runs_clear_thread_of_deleted_conversation();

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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schema_problems() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    WITH tally (rule, side, workspace_id, n) AS (
        SELECT 'observation_links pin rows and observation_pins', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'pin' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links pin rows and observation_pins', 'old', workspace_id, count(*) FROM observation_pins GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'link' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'old', workspace_id, count(*) FROM observation_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'new', workspace_id, count(*) FROM access_requests WHERE target_kind = 'datasource' GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'old', workspace_id, count(*) FROM datasource_access_requests GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind tools and mcp_sources', 'new', workspace_id, count(*) FROM datasources WHERE kind = 'tools' GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind tools and mcp_sources', 'old', workspace_id, count(*) FROM mcp_sources GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind import and grafana_connections', 'new', workspace_id, count(*) FROM datasources WHERE kind = 'import' GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind import and grafana_connections', 'old', workspace_id, count(*) FROM grafana_connections GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'new', workspace_id, count(*) FROM provisioned_files GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM provisioned_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM applied_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM provision_errors GROUP BY workspace_id
        UNION ALL SELECT 'mcp_source_tools with a datasource_id and all mcp_source_tools', 'new', workspace_id, count(*) FROM mcp_source_tools WHERE datasource_id IS NOT NULL GROUP BY workspace_id
        UNION ALL SELECT 'mcp_source_tools with a datasource_id and all mcp_source_tools', 'old', workspace_id, count(*) FROM mcp_source_tools GROUP BY workspace_id
        UNION ALL SELECT 'grafana_syncs with a datasource_id and all grafana_syncs', 'new', workspace_id, count(*) FROM grafana_syncs WHERE datasource_id IS NOT NULL GROUP BY workspace_id
        UNION ALL SELECT 'grafana_syncs with a datasource_id and all grafana_syncs', 'old', workspace_id, count(*) FROM grafana_syncs GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'new', workspace_id, count(*) FROM thread_id_map GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'old', workspace_id, count(*) FROM threads GROUP BY workspace_id
    ),
    broken (workspace_id, what) AS (
        SELECT c.workspace_id, 'chats with no private conversation of the same id, owner and subject'
        FROM chats c
        WHERE NOT (c.owner_kind = 'service_account' AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id))
          AND NOT EXISTS (
              SELECT 1 FROM conversations v
              WHERE v.workspace_id = c.workspace_id AND v.id = c.id AND v.visibility = 'private'
                AND v.owner_kind = CASE c.owner_kind WHEN 'user' THEN 'person' ELSE 'agent' END
                AND v.owner_id IS NOT DISTINCT FROM CASE c.owner_kind WHEN 'user' THEN c.owner_id
                    ELSE (SELECT a.id FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id) END
                AND v.dashboard_id IS NOT DISTINCT FROM c.dashboard_id AND v.observation_id IS NOT DISTINCT FROM c.observation_id)
        UNION ALL
        SELECT v.workspace_id, 'private conversations with no chats row'
        FROM conversations v
        WHERE v.visibility = 'private' AND NOT EXISTS (SELECT 1 FROM chats c WHERE c.workspace_id = v.workspace_id AND c.id = v.id)
        UNION ALL
        SELECT tm.workspace_id, 'thread_messages with no message of the same id, body and creation time in their thread conversation'
        FROM thread_messages tm
        LEFT JOIN thread_id_map mp ON mp.workspace_id = tm.workspace_id AND mp.thread_id = tm.thread_id
        WHERE NOT EXISTS (
            SELECT 1 FROM messages m
            WHERE m.workspace_id = tm.workspace_id AND m.id = tm.id AND m.body = tm.body AND m.created_at = tm.created_at AND m.conversation_id = mp.conversation_id)
        UNION ALL
        SELECT t.workspace_id, 'threads whose map row or messages do not put their first message at the root of the others'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id
        CROSS JOIN LATERAL (SELECT (t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL) AS page,
            (SELECT x.id FROM thread_messages x WHERE x.thread_id = t.id ORDER BY x.created_at, x.id LIMIT 1) AS root_id) s
        WHERE mp.message_id IS DISTINCT FROM CASE WHEN s.page THEN NULL ELSE s.root_id END
           OR EXISTS (
               SELECT 1 FROM thread_messages x JOIN messages m ON m.workspace_id = x.workspace_id AND m.id = x.id
               WHERE x.thread_id = t.id AND m.thread_id IS DISTINCT FROM CASE WHEN s.page OR x.id = s.root_id THEN NULL ELSE s.root_id END)
        UNION ALL
        SELECT t.workspace_id, 'annotation and finding threads whose first message does not carry the anchor that names them'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id AND mp.message_id IS NOT NULL
        JOIN messages m ON m.workspace_id = t.workspace_id AND m.id = mp.message_id
        WHERE (t.finding_id IS NOT NULL AND m.refs #>> '{anchor,finding_id}' IS DISTINCT FROM t.finding_id::text)
           OR (t.finding_id IS NULL AND t.annotation_id IS NOT NULL AND m.refs #>> '{anchor,annotation_id}' IS DISTINCT FROM t.annotation_id::text)
        UNION ALL
        SELECT n.workspace_id, 'runs in a conversation with no message that started them'
        FROM runs n
        WHERE n.conversation_id IS NOT NULL AND n.message_id IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM agent_requests r JOIN thread_id_map mp ON mp.workspace_id = r.workspace_id AND mp.thread_id = r.comment_id AND mp.message_id IS NULL
              WHERE r.id = n.id)
        UNION ALL
        SELECT m.workspace_id, 'runs with more than one run message'
        FROM messages m
        WHERE m.kind = 'run'
        GROUP BY m.workspace_id, m.run_id
        HAVING count(*) > 1
        UNION ALL
        SELECT m.workspace_id, 'run messages outside the thread of the message that started their run'
        FROM messages m
        JOIN runs n ON n.workspace_id = m.workspace_id AND n.id = m.run_id
        JOIN messages x ON x.workspace_id = n.workspace_id AND x.id = n.message_id
        WHERE m.kind = 'run'
          AND m.thread_id IS DISTINCT FROM CASE
              WHEN EXISTS (SELECT 1 FROM thread_messages tm JOIN threads t ON t.id = tm.thread_id WHERE tm.id = x.id AND t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL) THEN NULL
              ELSE COALESCE(x.thread_id, x.id) END
        UNION ALL
        SELECT v.workspace_id, 'dashboard_versions made by a run that lack the run_id or the version output'
        FROM dashboard_versions v
        WHERE v.agent_request_id IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = v.agent_request_id)
          AND (v.run_id IS DISTINCT FROM v.agent_request_id
               OR NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = v.agent_request_id AND o.kind = 'version' AND o.ref_id = v.dashboard_id AND o.ref_version = v.version))
        UNION ALL
        SELECT p.workspace_id, 'proposals made by a run that lack the proposal output'
        FROM proposals p
        WHERE p.run_id IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = p.run_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = p.run_id AND o.kind = 'proposal' AND o.ref_id = p.id)
        UNION ALL
        SELECT f.workspace_id, 'findings whose answer_id is not the run they were saved by'
        FROM findings f
        WHERE f.agent_request_id IS NOT NULL AND f.answer_id <> f.agent_request_id
        UNION ALL
        SELECT n.workspace_id, 'runs whose last_output_seq is below the seq of one of their outputs'
        FROM runs n
        WHERE n.last_output_seq < (SELECT max(o.seq) FROM run_outputs o WHERE o.run_id = n.id)
        UNION ALL
        SELECT tr.workspace_id, 'thread_reads with no read row in person_state'
        FROM thread_reads tr
        JOIN thread_id_map mp ON mp.workspace_id = tr.workspace_id AND mp.thread_id = tr.thread_id
        WHERE NOT EXISTS (
            SELECT 1 FROM person_state p
            WHERE p.workspace_id = tr.workspace_id AND p.user_id = tr.user_id AND p.kind = 'read'
              AND p.target_kind = CASE WHEN mp.message_id IS NULL THEN 'conversation' ELSE 'message' END
              AND p.target_id = COALESCE(mp.message_id, mp.conversation_id))
        UNION ALL
        SELECT d.workspace_id, 'dashboards with a dashboard_health row but no health'
        FROM dashboards d
        JOIN dashboard_health h ON h.workspace_id = d.workspace_id AND h.dashboard_id = d.id
        WHERE d.health IS NULL
        UNION ALL
        SELECT d.workspace_id, 'dashboards with an imports row but no import'
        FROM dashboards d
        JOIN imports i ON i.workspace_id = d.workspace_id AND i.dashboard_id = d.id
        WHERE d.import IS NULL
        UNION ALL
        SELECT d.workspace_id, 'dashboards of the starter content that are not created_via starter'
        FROM dashboards d
        WHERE d.created_via <> 'starter'
          AND (d.id IN (SELECT s.ref FROM starter_content s WHERE s.workspace_id = d.workspace_id AND s.key LIKE 'audit/dashboards/%')
            OR (d.created_by_kind = 'service_account' AND d.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67'
                AND EXISTS (SELECT 1 FROM folders f
                    WHERE f.workspace_id = d.workspace_id AND f.id = d.folder_id AND f.admins_only
                      AND f.created_by_kind = 'service_account' AND f.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67')))
        UNION ALL
        SELECT m.workspace_id, 'messages whose mentions differ from their thread_mentions rows'
        FROM messages m
        JOIN (SELECT workspace_id, message_id, count(*) AS n FROM thread_mentions GROUP BY workspace_id, message_id) x ON x.workspace_id = m.workspace_id AND x.message_id = m.id
        WHERE COALESCE(jsonb_array_length(m.refs -> 'mentions'), 0) <> x.n
        UNION ALL
        SELECT w.id, 'workspaces without exactly one Observer agent'
        FROM workspaces w
        WHERE (NULLIF(current_setting('slashobserve.workspace_id', true), '') IS NULL OR w.id = NULLIF(current_setting('slashobserve.workspace_id', true), '')::uuid)
          AND (SELECT count(*) FROM agents a WHERE a.workspace_id = w.id AND a.builtin AND a.owner_id IS NULL) <> 1
        UNION ALL
        SELECT u.workspace_id, 'grants and service accounts that requests, threads or chats use with no agent row'
        FROM (
            WITH used AS (
                SELECT workspace_id, 'grant' AS kind, assigned_id AS id FROM agent_requests WHERE assigned_kind = 'grant'
                UNION SELECT workspace_id, 'grant', agent_id FROM threads WHERE agent_kind = 'grant'
                UNION SELECT workspace_id, 'service_account', assigned_id FROM agent_requests WHERE assigned_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', agent_id FROM threads WHERE agent_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', owner_id FROM chats WHERE owner_kind = 'service_account'
            )
            SELECT g.workspace_id FROM oauth_grants g
            JOIN used x ON x.kind = 'grant' AND x.workspace_id = g.workspace_id AND x.id = g.id
            WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = g.workspace_id AND a.grant_id = g.id)
            UNION ALL
            SELECT s.workspace_id FROM service_accounts s
            JOIN used x ON x.kind = 'service_account' AND x.workspace_id = s.workspace_id AND x.id = s.id
            WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = s.workspace_id AND a.service_account_id = s.id)
        ) u
        UNION ALL
        SELECT t.workspace_id, 'run_tokens whose run_id is not their agent_request_id'
        FROM run_tokens t
        WHERE t.run_id IS DISTINCT FROM t.agent_request_id AND EXISTS (SELECT 1 FROM runs n WHERE n.id = t.agent_request_id)
    )
    SELECT format('%s differ in workspace %s: %s in the new table, %s in the old one',
                  rule, workspace_id, COALESCE(sum(n) FILTER (WHERE side = 'new'), 0), COALESCE(sum(n) FILTER (WHERE side = 'old'), 0))
    FROM tally
    GROUP BY rule, workspace_id
    HAVING COALESCE(sum(n) FILTER (WHERE side = 'new'), 0) <> COALESCE(sum(n) FILTER (WHERE side = 'old'), 0)
    UNION ALL
    SELECT format('workspace %s holds %s access requests of a dashboard or observation without their target_kind and target_id', workspace_id, count(*))
    FROM access_requests
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL)
      AND (target_kind IS NULL OR target_id IS DISTINCT FROM COALESCE(dashboard_id, observation_id))
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s access requests with no decision that are no longer open', workspace_id, count(*))
    FROM access_requests r
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL) AND decision IS NULL
      AND NOT (r.granted_at IS NULL
           AND r.created_at >= COALESCE((SELECT tstamp FROM slashobserve_migrations WHERE version_id = 65 AND is_applied ORDER BY id DESC LIMIT 1), now()) - interval '30 days'
           AND NOT EXISTS (SELECT 1 FROM person_state s WHERE s.kind = 'inbox_item' AND s.seq = r.activity_seq AND s.done AND s.user_id = ANY(r.granters)))
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s dashboard_views rows without day, views or last_viewed_at', workspace_id, count(*))
    FROM dashboard_views
    WHERE day IS NULL OR views IS NULL OR last_viewed_at IS NULL
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s mcp_source_tools or grafana_syncs that point at a datasource other than their source or connection', workspace_id, count(*))
    FROM (
        SELECT workspace_id FROM mcp_source_tools WHERE datasource_id IS NOT NULL AND datasource_id <> source_id
        UNION ALL
        SELECT workspace_id FROM grafana_syncs WHERE datasource_id IS NOT NULL AND datasource_id <> connection_id
    ) pointing_elsewhere
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s grafana_syncs whose items differ in number from their grafana_sync_items rows', s.workspace_id, count(*))
    FROM grafana_syncs s
    LEFT JOIN (SELECT workspace_id, sync_id, count(*) AS n FROM grafana_sync_items GROUP BY workspace_id, sync_id) i
        ON i.workspace_id = s.workspace_id AND i.sync_id = s.id
    WHERE jsonb_array_length(s.items) <> COALESCE(i.n, 0)
    GROUP BY s.workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s model_provider_lists rows that their provider does not show a copy of', l.workspace_id, count(*))
    FROM model_provider_lists l
    JOIN model_providers p ON p.workspace_id = l.workspace_id AND p.uid = l.provider
    WHERE (l.fetched_at IS NOT NULL OR l.failure IS NOT NULL OR l.models <> '[]'::jsonb OR cardinality(l.hidden) > 0)
      AND p.listed_at IS NULL AND p.list_failure IS NULL AND p.listed_models = '[]'::jsonb AND cardinality(p.hidden_models) = 0
    GROUP BY l.workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s %s', workspace_id, count(*), what)
    FROM broken
    GROUP BY workspace_id, what
    UNION ALL
    SELECT format('workspace %s holds %s runs whose thread_id names a message that is itself a reply', r.workspace_id, count(*))
    FROM runs r
    JOIN messages m ON m.workspace_id = r.workspace_id AND m.id = r.thread_id
    WHERE m.thread_id IS NOT NULL
    GROUP BY r.workspace_id
    UNION ALL
    SELECT 'the audit export job state is behind audit_export_cursor'
    FROM audit_export_cursor c
    WHERE NOT EXISTS (
        SELECT 1 FROM jobs j
        WHERE j.name = 'audit_export' AND j.state ? 'xid' AND j.state ? 'seq'
          AND ((j.state ->> 'xid')::xid8, (j.state ->> 'seq')::bigint) >= (c.xid, c.seq)
    )
$$;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER runs_clear_thread_before_conversation_delete ON conversations;
DROP FUNCTION runs_clear_thread_of_deleted_conversation();
DROP VIEW run_rows;
CREATE VIEW run_rows WITH (security_invoker = true) AS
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
    (f.id IS NOT NULL)::boolean AS has_finding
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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schema_problems() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    WITH tally (rule, side, workspace_id, n) AS (
        SELECT 'observation_links pin rows and observation_pins', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'pin' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links pin rows and observation_pins', 'old', workspace_id, count(*) FROM observation_pins GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'link' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'old', workspace_id, count(*) FROM observation_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'new', workspace_id, count(*) FROM access_requests WHERE target_kind = 'datasource' GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'old', workspace_id, count(*) FROM datasource_access_requests GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind tools and mcp_sources', 'new', workspace_id, count(*) FROM datasources WHERE kind = 'tools' GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind tools and mcp_sources', 'old', workspace_id, count(*) FROM mcp_sources GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind import and grafana_connections', 'new', workspace_id, count(*) FROM datasources WHERE kind = 'import' GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind import and grafana_connections', 'old', workspace_id, count(*) FROM grafana_connections GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'new', workspace_id, count(*) FROM provisioned_files GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM provisioned_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM applied_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM provision_errors GROUP BY workspace_id
        UNION ALL SELECT 'mcp_source_tools with a datasource_id and all mcp_source_tools', 'new', workspace_id, count(*) FROM mcp_source_tools WHERE datasource_id IS NOT NULL GROUP BY workspace_id
        UNION ALL SELECT 'mcp_source_tools with a datasource_id and all mcp_source_tools', 'old', workspace_id, count(*) FROM mcp_source_tools GROUP BY workspace_id
        UNION ALL SELECT 'grafana_syncs with a datasource_id and all grafana_syncs', 'new', workspace_id, count(*) FROM grafana_syncs WHERE datasource_id IS NOT NULL GROUP BY workspace_id
        UNION ALL SELECT 'grafana_syncs with a datasource_id and all grafana_syncs', 'old', workspace_id, count(*) FROM grafana_syncs GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'new', workspace_id, count(*) FROM thread_id_map GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'old', workspace_id, count(*) FROM threads GROUP BY workspace_id
    ),
    broken (workspace_id, what) AS (
        SELECT c.workspace_id, 'chats with no private conversation of the same id, owner and subject'
        FROM chats c
        WHERE NOT (c.owner_kind = 'service_account' AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id))
          AND NOT EXISTS (
              SELECT 1 FROM conversations v
              WHERE v.workspace_id = c.workspace_id AND v.id = c.id AND v.visibility = 'private'
                AND v.owner_kind = CASE c.owner_kind WHEN 'user' THEN 'person' ELSE 'agent' END
                AND v.owner_id IS NOT DISTINCT FROM CASE c.owner_kind WHEN 'user' THEN c.owner_id
                    ELSE (SELECT a.id FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id) END
                AND v.dashboard_id IS NOT DISTINCT FROM c.dashboard_id AND v.observation_id IS NOT DISTINCT FROM c.observation_id)
        UNION ALL
        SELECT v.workspace_id, 'private conversations with no chats row'
        FROM conversations v
        WHERE v.visibility = 'private' AND NOT EXISTS (SELECT 1 FROM chats c WHERE c.workspace_id = v.workspace_id AND c.id = v.id)
        UNION ALL
        SELECT tm.workspace_id, 'thread_messages with no message of the same id, body and creation time in their thread conversation'
        FROM thread_messages tm
        LEFT JOIN thread_id_map mp ON mp.workspace_id = tm.workspace_id AND mp.thread_id = tm.thread_id
        WHERE NOT EXISTS (
            SELECT 1 FROM messages m
            WHERE m.workspace_id = tm.workspace_id AND m.id = tm.id AND m.body = tm.body AND m.created_at = tm.created_at AND m.conversation_id = mp.conversation_id)
        UNION ALL
        SELECT t.workspace_id, 'threads whose map row or messages do not put their first message at the root of the others'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id
        CROSS JOIN LATERAL (SELECT (t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL) AS page,
            (SELECT x.id FROM thread_messages x WHERE x.thread_id = t.id ORDER BY x.created_at, x.id LIMIT 1) AS root_id) s
        WHERE mp.message_id IS DISTINCT FROM CASE WHEN s.page THEN NULL ELSE s.root_id END
           OR EXISTS (
               SELECT 1 FROM thread_messages x JOIN messages m ON m.workspace_id = x.workspace_id AND m.id = x.id
               WHERE x.thread_id = t.id AND m.thread_id IS DISTINCT FROM CASE WHEN s.page OR x.id = s.root_id THEN NULL ELSE s.root_id END)
        UNION ALL
        SELECT t.workspace_id, 'annotation and finding threads whose first message does not carry the anchor that names them'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id AND mp.message_id IS NOT NULL
        JOIN messages m ON m.workspace_id = t.workspace_id AND m.id = mp.message_id
        WHERE (t.finding_id IS NOT NULL AND m.refs #>> '{anchor,finding_id}' IS DISTINCT FROM t.finding_id::text)
           OR (t.finding_id IS NULL AND t.annotation_id IS NOT NULL AND m.refs #>> '{anchor,annotation_id}' IS DISTINCT FROM t.annotation_id::text)
        UNION ALL
        SELECT n.workspace_id, 'runs in a conversation with no message that started them'
        FROM runs n
        WHERE n.conversation_id IS NOT NULL AND n.message_id IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM agent_requests r JOIN thread_id_map mp ON mp.workspace_id = r.workspace_id AND mp.thread_id = r.comment_id AND mp.message_id IS NULL
              WHERE r.id = n.id)
        UNION ALL
        SELECT m.workspace_id, 'runs with more than one run message'
        FROM messages m
        WHERE m.kind = 'run'
        GROUP BY m.workspace_id, m.run_id
        HAVING count(*) > 1
        UNION ALL
        SELECT m.workspace_id, 'run messages outside the thread of the message that started their run'
        FROM messages m
        JOIN runs n ON n.workspace_id = m.workspace_id AND n.id = m.run_id
        JOIN messages x ON x.workspace_id = n.workspace_id AND x.id = n.message_id
        WHERE m.kind = 'run'
          AND m.thread_id IS DISTINCT FROM CASE
              WHEN EXISTS (SELECT 1 FROM thread_messages tm JOIN threads t ON t.id = tm.thread_id WHERE tm.id = x.id AND t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL) THEN NULL
              ELSE COALESCE(x.thread_id, x.id) END
        UNION ALL
        SELECT v.workspace_id, 'dashboard_versions made by a run that lack the run_id or the version output'
        FROM dashboard_versions v
        WHERE v.agent_request_id IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = v.agent_request_id)
          AND (v.run_id IS DISTINCT FROM v.agent_request_id
               OR NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = v.agent_request_id AND o.kind = 'version' AND o.ref_id = v.dashboard_id AND o.ref_version = v.version))
        UNION ALL
        SELECT p.workspace_id, 'proposals made by a run that lack the proposal output'
        FROM proposals p
        WHERE p.run_id IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = p.run_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = p.run_id AND o.kind = 'proposal' AND o.ref_id = p.id)
        UNION ALL
        SELECT f.workspace_id, 'findings whose answer_id is not the run they were saved by'
        FROM findings f
        WHERE f.agent_request_id IS NOT NULL AND f.answer_id <> f.agent_request_id
        UNION ALL
        SELECT n.workspace_id, 'runs whose last_output_seq is below the seq of one of their outputs'
        FROM runs n
        WHERE n.last_output_seq < (SELECT max(o.seq) FROM run_outputs o WHERE o.run_id = n.id)
        UNION ALL
        SELECT tr.workspace_id, 'thread_reads with no read row in person_state'
        FROM thread_reads tr
        JOIN thread_id_map mp ON mp.workspace_id = tr.workspace_id AND mp.thread_id = tr.thread_id
        WHERE NOT EXISTS (
            SELECT 1 FROM person_state p
            WHERE p.workspace_id = tr.workspace_id AND p.user_id = tr.user_id AND p.kind = 'read'
              AND p.target_kind = CASE WHEN mp.message_id IS NULL THEN 'conversation' ELSE 'message' END
              AND p.target_id = COALESCE(mp.message_id, mp.conversation_id))
        UNION ALL
        SELECT d.workspace_id, 'dashboards with a dashboard_health row but no health'
        FROM dashboards d
        JOIN dashboard_health h ON h.workspace_id = d.workspace_id AND h.dashboard_id = d.id
        WHERE d.health IS NULL
        UNION ALL
        SELECT d.workspace_id, 'dashboards with an imports row but no import'
        FROM dashboards d
        JOIN imports i ON i.workspace_id = d.workspace_id AND i.dashboard_id = d.id
        WHERE d.import IS NULL
        UNION ALL
        SELECT d.workspace_id, 'dashboards of the starter content that are not created_via starter'
        FROM dashboards d
        WHERE d.created_via <> 'starter'
          AND (d.id IN (SELECT s.ref FROM starter_content s WHERE s.workspace_id = d.workspace_id AND s.key LIKE 'audit/dashboards/%')
            OR (d.created_by_kind = 'service_account' AND d.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67'
                AND EXISTS (SELECT 1 FROM folders f
                    WHERE f.workspace_id = d.workspace_id AND f.id = d.folder_id AND f.admins_only
                      AND f.created_by_kind = 'service_account' AND f.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67')))
        UNION ALL
        SELECT m.workspace_id, 'messages whose mentions differ from their thread_mentions rows'
        FROM messages m
        JOIN (SELECT workspace_id, message_id, count(*) AS n FROM thread_mentions GROUP BY workspace_id, message_id) x ON x.workspace_id = m.workspace_id AND x.message_id = m.id
        WHERE COALESCE(jsonb_array_length(m.refs -> 'mentions'), 0) <> x.n
        UNION ALL
        SELECT w.id, 'workspaces without exactly one Observer agent'
        FROM workspaces w
        WHERE (NULLIF(current_setting('slashobserve.workspace_id', true), '') IS NULL OR w.id = NULLIF(current_setting('slashobserve.workspace_id', true), '')::uuid)
          AND (SELECT count(*) FROM agents a WHERE a.workspace_id = w.id AND a.builtin AND a.owner_id IS NULL) <> 1
        UNION ALL
        SELECT u.workspace_id, 'grants and service accounts that requests, threads or chats use with no agent row'
        FROM (
            WITH used AS (
                SELECT workspace_id, 'grant' AS kind, assigned_id AS id FROM agent_requests WHERE assigned_kind = 'grant'
                UNION SELECT workspace_id, 'grant', agent_id FROM threads WHERE agent_kind = 'grant'
                UNION SELECT workspace_id, 'service_account', assigned_id FROM agent_requests WHERE assigned_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', agent_id FROM threads WHERE agent_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', owner_id FROM chats WHERE owner_kind = 'service_account'
            )
            SELECT g.workspace_id FROM oauth_grants g
            JOIN used x ON x.kind = 'grant' AND x.workspace_id = g.workspace_id AND x.id = g.id
            WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = g.workspace_id AND a.grant_id = g.id)
            UNION ALL
            SELECT s.workspace_id FROM service_accounts s
            JOIN used x ON x.kind = 'service_account' AND x.workspace_id = s.workspace_id AND x.id = s.id
            WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = s.workspace_id AND a.service_account_id = s.id)
        ) u
        UNION ALL
        SELECT t.workspace_id, 'run_tokens whose run_id is not their agent_request_id'
        FROM run_tokens t
        WHERE t.run_id IS DISTINCT FROM t.agent_request_id AND EXISTS (SELECT 1 FROM runs n WHERE n.id = t.agent_request_id)
    )
    SELECT format('%s differ in workspace %s: %s in the new table, %s in the old one',
                  rule, workspace_id, COALESCE(sum(n) FILTER (WHERE side = 'new'), 0), COALESCE(sum(n) FILTER (WHERE side = 'old'), 0))
    FROM tally
    GROUP BY rule, workspace_id
    HAVING COALESCE(sum(n) FILTER (WHERE side = 'new'), 0) <> COALESCE(sum(n) FILTER (WHERE side = 'old'), 0)
    UNION ALL
    SELECT format('workspace %s holds %s access requests of a dashboard or observation without their target_kind and target_id', workspace_id, count(*))
    FROM access_requests
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL)
      AND (target_kind IS NULL OR target_id IS DISTINCT FROM COALESCE(dashboard_id, observation_id))
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s access requests with no decision that are no longer open', workspace_id, count(*))
    FROM access_requests r
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL) AND decision IS NULL
      AND NOT (r.granted_at IS NULL
           AND r.created_at >= COALESCE((SELECT tstamp FROM slashobserve_migrations WHERE version_id = 65 AND is_applied ORDER BY id DESC LIMIT 1), now()) - interval '30 days'
           AND NOT EXISTS (SELECT 1 FROM person_state s WHERE s.kind = 'inbox_item' AND s.seq = r.activity_seq AND s.done AND s.user_id = ANY(r.granters)))
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s dashboard_views rows without day, views or last_viewed_at', workspace_id, count(*))
    FROM dashboard_views
    WHERE day IS NULL OR views IS NULL OR last_viewed_at IS NULL
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s mcp_source_tools or grafana_syncs that point at a datasource other than their source or connection', workspace_id, count(*))
    FROM (
        SELECT workspace_id FROM mcp_source_tools WHERE datasource_id IS NOT NULL AND datasource_id <> source_id
        UNION ALL
        SELECT workspace_id FROM grafana_syncs WHERE datasource_id IS NOT NULL AND datasource_id <> connection_id
    ) pointing_elsewhere
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s grafana_syncs whose items differ in number from their grafana_sync_items rows', s.workspace_id, count(*))
    FROM grafana_syncs s
    LEFT JOIN (SELECT workspace_id, sync_id, count(*) AS n FROM grafana_sync_items GROUP BY workspace_id, sync_id) i
        ON i.workspace_id = s.workspace_id AND i.sync_id = s.id
    WHERE jsonb_array_length(s.items) <> COALESCE(i.n, 0)
    GROUP BY s.workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s model_provider_lists rows that their provider does not show a copy of', l.workspace_id, count(*))
    FROM model_provider_lists l
    JOIN model_providers p ON p.workspace_id = l.workspace_id AND p.uid = l.provider
    WHERE (l.fetched_at IS NOT NULL OR l.failure IS NOT NULL OR l.models <> '[]'::jsonb OR cardinality(l.hidden) > 0)
      AND p.listed_at IS NULL AND p.list_failure IS NULL AND p.listed_models = '[]'::jsonb AND cardinality(p.hidden_models) = 0
    GROUP BY l.workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s %s', workspace_id, count(*), what)
    FROM broken
    GROUP BY workspace_id, what
    UNION ALL
    SELECT 'the audit export job state is behind audit_export_cursor'
    FROM audit_export_cursor c
    WHERE NOT EXISTS (
        SELECT 1 FROM jobs j
        WHERE j.name = 'audit_export' AND j.state ? 'xid' AND j.state ? 'seq'
          AND ((j.state ->> 'xid')::xid8, (j.state ->> 'seq')::bigint) >= (c.xid, c.seq)
    )
$$;
-- +goose StatementEnd

ALTER TABLE runs DROP CONSTRAINT runs_thread_requires_conversation_check;
ALTER TABLE runs DROP CONSTRAINT runs_thread_id_fkey;
