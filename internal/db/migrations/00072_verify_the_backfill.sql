-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION schema_problems() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    WITH tally (rule, side, workspace_id, n) AS (
        SELECT 'person_state star rows and dashboard_stars', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'star' GROUP BY workspace_id
        UNION ALL SELECT 'person_state star rows and dashboard_stars', 'old', workspace_id, count(*) FROM dashboard_stars GROUP BY workspace_id
        UNION ALL SELECT 'person_state home rows and home_dashboards', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'home' GROUP BY workspace_id
        UNION ALL SELECT 'person_state home rows and home_dashboards', 'old', workspace_id, count(*) FROM home_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_item rows and inbox_item_states', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'inbox_item' GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_item rows and inbox_item_states', 'old', workspace_id, count(*) FROM inbox_item_states GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_cursor rows and inbox_cursors', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'inbox_cursor' GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_cursor rows and inbox_cursors', 'old', workspace_id, count(*) FROM inbox_cursors GROUP BY workspace_id
        UNION ALL SELECT 'observation_links pin rows and observation_pins', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'pin' GROUP BY workspace_id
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
        UNION ALL SELECT 'runs and agent_requests plus findings with no run', 'new', workspace_id, count(*) FROM runs GROUP BY workspace_id
        UNION ALL SELECT 'runs and agent_requests plus findings with no run', 'old', workspace_id, count(*) FROM agent_requests GROUP BY workspace_id
        UNION ALL SELECT 'runs and agent_requests plus findings with no run', 'old', workspace_id, count(*) FROM findings WHERE agent_request_id IS NULL GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'new', workspace_id, count(*) FROM thread_id_map GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'old', workspace_id, count(*) FROM threads GROUP BY workspace_id
        UNION ALL SELECT 'answer outputs and findings', 'new', workspace_id, count(*) FROM run_outputs WHERE kind = 'answer' GROUP BY workspace_id
        UNION ALL SELECT 'answer outputs and findings', 'old', workspace_id, count(*) FROM findings GROUP BY workspace_id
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
        SELECT r.workspace_id, 'agent_requests with no run of the same id'
        FROM agent_requests r
        WHERE NOT EXISTS (SELECT 1 FROM runs n WHERE n.id = r.id)
        UNION ALL
        SELECT n.workspace_id, 'runs that are neither an agent request nor the system run of a finding with no run'
        FROM runs n
        WHERE NOT EXISTS (SELECT 1 FROM agent_requests r WHERE r.id = n.id)
          AND NOT (n.origin = 'system' AND EXISTS (SELECT 1 FROM findings f WHERE f.id = n.id AND f.agent_request_id IS NULL))
        UNION ALL
        SELECT n.workspace_id, 'runs whose event count differs from their steps, check failures and cancel request'
        FROM runs n
        JOIN agent_requests r ON r.workspace_id = n.workspace_id AND r.id = n.id
        CROSS JOIN LATERAL (SELECT COALESCE(jsonb_array_length(r.steps), 0) + (r.check_failures > 0)::int + (r.cancel_requested_at IS NOT NULL)::int AS expected) e
        WHERE n.last_event_seq <> e.expected OR (SELECT count(*) FROM run_events x WHERE x.run_id = n.id) <> e.expected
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
        SELECT n.workspace_id, 'runs of a copied chat that are not a message of their own in that chat with the prompt as the body'
        FROM agent_requests r
        JOIN runs n ON n.workspace_id = r.workspace_id AND n.id = r.id
        JOIN conversations v ON v.workspace_id = r.workspace_id AND v.id = r.chat_id
        WHERE NOT (NOT n.read_restricted AND EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = n.workspace_id AND a.id::text = n.input #>> '{scope,agent,id}' AND a.owner_id IS NOT NULL))
          AND (n.message_id IS DISTINCT FROM n.id OR n.conversation_id IS DISTINCT FROM r.chat_id
               OR NOT EXISTS (SELECT 1 FROM messages m WHERE m.workspace_id = n.workspace_id AND m.id = n.id AND m.body = r.prompt))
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
        SELECT q.workspace_id, 'queued chat turns without exactly one queued message carrying their client id'
        FROM chat_queued_turns q
        JOIN conversations v ON v.workspace_id = q.workspace_id AND v.id = q.chat_id
        WHERE NOT (EXISTS (SELECT 1 FROM messages m WHERE m.workspace_id = q.workspace_id AND m.conversation_id = q.chat_id AND m.state <> 'queued' AND m.client_id = q.client_id::text)
            OR EXISTS (SELECT 1 FROM agent_requests r WHERE r.workspace_id = q.workspace_id AND r.chat_id = q.chat_id AND r.client_id = q.client_id))
          AND (SELECT count(*) FROM messages m WHERE m.workspace_id = q.workspace_id AND m.conversation_id = q.chat_id AND m.state = 'queued' AND m.client_id = q.client_id::text) <> 1
        UNION ALL
        SELECT n.workspace_id, 'saved agent runs outside their agent conversation or not started from a top-level wake or system message'
        FROM runs n
        JOIN agents a ON a.workspace_id = n.workspace_id AND a.id::text = n.input #>> '{scope,agent,id}' AND a.builtin AND a.owner_id IS NOT NULL
        WHERE NOT n.read_restricted
          AND NOT (
              EXISTS (SELECT 1 FROM conversations c WHERE c.workspace_id = a.workspace_id AND c.id = n.conversation_id AND c.visibility = 'shared' AND c.subject_kind = 'agent' AND c.agent_id = a.id)
              AND EXISTS (SELECT 1 FROM messages m WHERE m.workspace_id = n.workspace_id AND m.id = n.message_id AND m.conversation_id = n.conversation_id AND m.kind IN ('wake', 'system') AND m.thread_id IS NULL))
        UNION ALL
        SELECT f.workspace_id, 'trigger firings of a saved agent run that do not name the message of that run'
        FROM agent_trigger_firings f
        JOIN runs n ON n.workspace_id = f.workspace_id AND n.id = f.run_id
        JOIN agents a ON a.workspace_id = n.workspace_id AND a.id::text = n.input #>> '{scope,agent,id}' AND a.builtin AND a.owner_id IS NOT NULL
        WHERE NOT n.read_restricted AND f.message_id IS DISTINCT FROM n.message_id
        UNION ALL
        SELECT f.workspace_id, 'findings that are not exactly one answer on their run with their title, markdown and evidence'
        FROM findings f
        WHERE (SELECT count(*) FROM run_outputs o
               WHERE o.workspace_id = f.workspace_id AND o.run_id = COALESCE(f.agent_request_id, f.id) AND o.kind = 'answer' AND o.body ->> 'finding_id' = f.id::text
                 AND o.body ->> 'title' IS NOT DISTINCT FROM f.title AND o.body ->> 'markdown' IS NOT DISTINCT FROM f.markdown AND o.body -> 'evidence' IS NOT DISTINCT FROM f.evidence) <> 1
        UNION ALL
        SELECT x.workspace_id, 'activity rows on a finding that has no answer output'
        FROM activity x
        JOIN findings f ON f.workspace_id = x.workspace_id AND f.id = x.finding_id
        WHERE NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.workspace_id = f.workspace_id AND o.kind = 'answer' AND o.body ->> 'finding_id' = f.id::text)
        UNION ALL
        SELECT t.workspace_id, 'threads on a finding that has no answer output'
        FROM threads t
        JOIN findings f ON f.workspace_id = t.workspace_id AND f.id = t.finding_id
        WHERE NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.workspace_id = f.workspace_id AND o.kind = 'answer' AND o.body ->> 'finding_id' = f.id::text)
        UNION ALL
        SELECT r.workspace_id, 'agent_requests that apply a finding whose run is not the applies_run_id of their run'
        FROM agent_requests r
        JOIN findings f ON f.workspace_id = r.workspace_id AND f.id = r.applies_finding_id
        JOIN runs n ON n.workspace_id = r.workspace_id AND n.id = r.id
        WHERE n.applies_run_id IS DISTINCT FROM COALESCE(f.agent_request_id, f.id)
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
        SELECT r.workspace_id, 'suggestions that lack the proposal output on a dashboard'
        FROM agent_requests r
        WHERE r.suggestion IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = r.id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'proposal' AND o.ref_kind = 'dashboard')
        UNION ALL
        SELECT b.workspace_id, 'agent_request_builds that lack the draft output'
        FROM agent_request_builds b
        WHERE EXISTS (SELECT 1 FROM runs n WHERE n.id = b.agent_request_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = b.agent_request_id AND o.kind = 'draft')
        UNION ALL
        SELECT p.workspace_id, 'evidence_pins that lack the placement output'
        FROM evidence_pins p
        WHERE EXISTS (SELECT 1 FROM runs n WHERE n.id = p.agent_request_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = p.agent_request_id AND o.kind = 'placement' AND o.body ->> 'pin_id' = p.id::text)
        UNION ALL
        SELECT s.workspace_id, 'kept findings, observation runs and run blocks of an observation that lack the block output'
        FROM (
            SELECT f.workspace_id, COALESCE(f.agent_request_id, f.id) AS run_id, f.observation_id FROM findings f WHERE f.kept_at IS NOT NULL AND f.observation_id IS NOT NULL
            UNION
            SELECT r.workspace_id, r.id, r.observation_id FROM agent_requests r WHERE r.observation_id IS NOT NULL
            UNION
            SELECT k.workspace_id, COALESCE(k.run_id, (k.body ->> 'run_id')::uuid), k.observation_id FROM observation_blocks k
            WHERE k.kind = 'run' AND (k.run_id IS NOT NULL OR k.body ? 'run_id')
        ) s
        WHERE EXISTS (SELECT 1 FROM runs n WHERE n.id = s.run_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = s.run_id AND o.kind = 'block' AND o.ref_id = s.observation_id)
        UNION ALL
        SELECT c.workspace_id, 'pinned or archived chats with no pin or archive for their owner'
        FROM chats c
        JOIN conversations v ON v.workspace_id = c.workspace_id AND v.id = c.id
        CROSS JOIN LATERAL (VALUES ('pin', c.pinned_at), ('archive', c.archived_at)) s(kind, at)
        WHERE c.owner_kind = 'user' AND s.at IS NOT NULL AND EXISTS (SELECT 1 FROM users u WHERE u.id = c.owner_id)
          AND NOT EXISTS (SELECT 1 FROM person_state p WHERE p.workspace_id = c.workspace_id AND p.user_id = c.owner_id AND p.kind = s.kind AND p.target_kind = 'conversation' AND p.target_id = c.id)
        UNION ALL
        SELECT r.workspace_id, 'pinned or archived agent_requests with no pin or archive for their requester'
        FROM agent_requests r
        JOIN runs n ON n.workspace_id = r.workspace_id AND n.id = r.id
        CROSS JOIN LATERAL (VALUES ('pin', r.pinned_at), ('archive', r.archived_at)) s(kind, at)
        WHERE r.requested_by_kind = 'user' AND s.at IS NOT NULL AND EXISTS (SELECT 1 FROM users u WHERE u.id = r.requested_by_id)
          AND NOT EXISTS (SELECT 1 FROM person_state p WHERE p.workspace_id = r.workspace_id AND p.user_id = r.requested_by_id AND p.kind = s.kind AND p.target_kind = 'run' AND p.target_id = r.id)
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
        SELECT n.workspace_id, 'runs whose session is not the state of the latest run_sessions row of their request'
        FROM runs n
        WHERE EXISTS (SELECT 1 FROM run_sessions s WHERE s.agent_request_id = n.id)
          AND n.session IS DISTINCT FROM (SELECT s.state FROM run_sessions s WHERE s.agent_request_id = n.id ORDER BY s.attempt DESC LIMIT 1)
        UNION ALL
        SELECT w.id, 'workspaces without exactly one Observer agent'
        FROM workspaces w
        WHERE (NULLIF(current_setting('slashobserve.workspace_id', true), '') IS NULL OR w.id = NULLIF(current_setting('slashobserve.workspace_id', true), '')::uuid)
          AND (SELECT count(*) FROM agents a WHERE a.workspace_id = w.id AND a.builtin AND a.owner_id IS NULL) <> 1
        UNION ALL
        SELECT u.workspace_id, 'grants and service accounts that requests, mentions, threads or chats use with no agent row'
        FROM (
            WITH used AS (
                SELECT workspace_id, 'grant' AS kind, assigned_id AS id FROM agent_requests WHERE assigned_kind = 'grant'
                UNION SELECT workspace_id, 'grant', agent_grant_id FROM thread_mentions WHERE agent_grant_id IS NOT NULL
                UNION SELECT workspace_id, 'grant', agent_id FROM threads WHERE agent_kind = 'grant'
                UNION SELECT workspace_id, 'service_account', assigned_id FROM agent_requests WHERE assigned_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', agent_service_account_id FROM thread_mentions WHERE agent_service_account_id IS NOT NULL
                UNION SELECT workspace_id, 'service_account', agent_id FROM threads WHERE agent_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', owner_id FROM chats WHERE owner_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', id FROM service_accounts WHERE takes_runs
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
           AND NOT EXISTS (SELECT 1 FROM inbox_item_states s WHERE s.seq = r.activity_seq AND s.done AND s.user_id = ANY(r.granters)))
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

-- +goose StatementBegin
CREATE FUNCTION schema_notes() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    SELECT format('%s chats owned by a service account with no agent were left out, and their runs have no conversation', count(*))
    FROM chats c
    WHERE c.owner_kind = 'service_account'
      AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id)
    HAVING count(*) > 0
    UNION ALL
    SELECT format('%s runs were copied as failed with interrupted_by_upgrade because a newer run was changing the same dashboard', count(*))
    FROM runs
    WHERE failure_code = 'interrupted_by_upgrade'
    HAVING count(*) > 0
    UNION ALL
    SELECT format('%s queued turns that had already started were left out', count(*))
    FROM chat_queued_turns q
    JOIN conversations v ON v.workspace_id = q.workspace_id AND v.id = q.chat_id
    WHERE (EXISTS (SELECT 1 FROM messages m WHERE m.workspace_id = q.workspace_id AND m.conversation_id = q.chat_id AND m.state <> 'queued' AND m.client_id = q.client_id::text)
          OR EXISTS (SELECT 1 FROM agent_requests r WHERE r.workspace_id = q.workspace_id AND r.chat_id = q.chat_id AND r.client_id = q.client_id))
    HAVING count(*) > 0
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    problems text;
BEGIN
    SELECT string_agg(problem, '; ' ORDER BY problem) INTO problems FROM schema_problems() AS problem;
    IF problems IS NULL THEN
        RETURN;
    END IF;
    IF current_setting('slashobserve.backfill_check', true) = 'warn' THEN
        RAISE WARNING 'the v0.1.8 backfill left rows behind and SLASHOBSERVE_BACKFILL_CHECK=warn lets the upgrade continue: %', problems;
        RETURN;
    END IF;
    RAISE EXCEPTION 'the v0.1.8 backfill left rows behind, so the upgrade stops: %. On a development database that ran an older build after the backfill, set SLASHOBSERVE_BACKFILL_CHECK=warn to continue; observe doctor keeps listing the problems', problems;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION schema_notes();
DROP FUNCTION schema_problems();
