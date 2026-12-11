-- +goose Up
CREATE POLICY audit_events_install_insert ON audit_events FOR INSERT
    WITH CHECK (scope = 'install' AND workspace_id IS NULL);
-- +goose StatementBegin
DO $$
DECLARE
  day date;
  names text[];
  skipped date[] := '{}';
  missing bigint;
BEGIN
  FOR day IN SELECT DISTINCT (occurred_at AT TIME ZONE 'UTC')::date FROM install_audit_events ORDER BY 1 LOOP
    names := ARRAY['audit_events_' || to_char(day, 'YYYYMMDD'), 'audit_events_' || to_char(day, 'YYYYMM'), 'audit_events_' || to_char(day, 'YYYY')];
    IF EXISTS (
      SELECT 1 FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
      WHERE i.inhparent = 'audit_events'::regclass AND c.relname = ANY(names) AND NOT i.inhdetachpending
    ) THEN
      CONTINUE;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_class c WHERE c.relname = ANY(names) AND c.relkind IN ('r', 'p')) THEN
      skipped := skipped || day;
      CONTINUE;
    END IF;
    PERFORM audit_events_add_partition(day);
  END LOOP;

  INSERT INTO audit_events (workspace_id, scope, id, occurred_at, category, action, outcome, reason, status, duration_ms, actor_kind, actor_id, actor_name, actor_role, initiator, agent_id, agent_name, run_id, auth_method, credential_id, origin,
    origin_client, tool, client_ip, user_agent, request_id, trace_id, http_method, route, target_kind, target_id, target_name, folder_id, dashboard_id, observation_id, thread_id, chat_id, datasource_uid, data, activity_seq, server_id, server_version)
  SELECT NULL, 'install', i.id, i.occurred_at, i.category, i.action, i.outcome, i.reason, i.status, i.duration_ms, i.actor_kind, i.actor_id, i.actor_name, i.actor_role, i.initiator, i.agent_id, i.agent_name, i.run_id, i.auth_method, i.credential_id, i.origin,
    i.origin_client, i.tool, i.client_ip, i.user_agent, i.request_id, i.trace_id, i.http_method, i.route, i.target_kind, i.target_id, i.target_name, i.folder_id, i.dashboard_id, i.observation_id, i.thread_id, i.chat_id, i.datasource_uid, i.data, i.activity_seq, i.server_id, i.server_version
  FROM install_audit_events i
  WHERE NOT ((i.occurred_at AT TIME ZONE 'UTC')::date = ANY(skipped))
    AND NOT EXISTS (SELECT 1 FROM audit_events a WHERE a.occurred_at = i.occurred_at AND a.id = i.id)
  ORDER BY i.seq
  ON CONFLICT DO NOTHING;

  SELECT count(*) INTO missing FROM install_audit_events i
  WHERE NOT ((i.occurred_at AT TIME ZONE 'UTC')::date = ANY(skipped))
    AND NOT EXISTS (SELECT 1 FROM audit_events a WHERE a.scope = 'install' AND a.occurred_at = i.occurred_at AND a.id = i.id);
  IF missing > 0 THEN
    RAISE EXCEPTION '% install audit events were not copied into audit_events, so the upgrade stops', missing;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
INSERT INTO install_audit_events (id, occurred_at, category, action, outcome, reason, status, duration_ms, actor_kind, actor_id, actor_name, actor_role, initiator, agent_id, agent_name, run_id, auth_method, credential_id, origin,
  origin_client, tool, client_ip, user_agent, request_id, trace_id, http_method, route, target_kind, target_id, target_name, folder_id, dashboard_id, observation_id, thread_id, chat_id, datasource_uid, data, activity_seq, server_id, server_version)
SELECT a.id, a.occurred_at, a.category, a.action, a.outcome, a.reason, a.status, a.duration_ms, a.actor_kind, a.actor_id, a.actor_name, a.actor_role, a.initiator, a.agent_id, a.agent_name, a.run_id, a.auth_method, a.credential_id, a.origin,
  a.origin_client, a.tool, a.client_ip, a.user_agent, a.request_id, a.trace_id, a.http_method, a.route, a.target_kind, a.target_id, a.target_name, a.folder_id, a.dashboard_id, a.observation_id, a.thread_id, a.chat_id, a.datasource_uid, a.data, a.activity_seq, a.server_id, a.server_version
FROM audit_events a
WHERE a.scope = 'install'
ORDER BY a.occurred_at, a.id
ON CONFLICT (id) DO NOTHING;
ALTER TABLE audit_events DISABLE TRIGGER audit_events_append_only;
DELETE FROM audit_events a USING install_audit_events i
WHERE a.scope = 'install' AND a.occurred_at = i.occurred_at AND a.id = i.id;
ALTER TABLE audit_events ENABLE TRIGGER audit_events_append_only;
DROP POLICY audit_events_install_insert ON audit_events;
