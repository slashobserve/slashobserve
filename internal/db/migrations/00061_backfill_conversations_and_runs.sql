-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
  orphaned_chats bigint;
  interrupted_runs bigint;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = 'person_state_target_key' AND indexdef LIKE '%target_kind%') THEN
    DROP INDEX IF EXISTS person_state_target_key;
    CREATE UNIQUE INDEX person_state_target_key ON person_state USING btree (workspace_id, user_id, kind, target_kind, target_id);
  END IF;

  CREATE TEMP TABLE backfill_chats ON COMMIT DROP AS
  SELECT c.* FROM chats c WHERE NOT EXISTS (SELECT 1 FROM conversations v WHERE v.id = c.id);

  DELETE FROM backfill_chats c
  WHERE c.owner_kind = 'service_account'
      AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id);
  GET DIAGNOSTICS orphaned_chats = ROW_COUNT;
  IF orphaned_chats > 0 THEN
    RAISE NOTICE 'left out % chats owned by a service account that no longer exists; their runs keep no conversation', orphaned_chats;
  END IF;

  INSERT INTO conversations (id, workspace_id, subject_kind, dashboard_id, observation_id, visibility, owner_kind, owner_id, title, responder_id, scope, created_at, last_message_at)
  SELECT c.id, c.workspace_id,
      CASE WHEN c.dashboard_id IS NOT NULL THEN 'dashboard' WHEN c.observation_id IS NOT NULL THEN 'observation' ELSE 'home' END,
      c.dashboard_id, c.observation_id, 'private',
      CASE c.owner_kind WHEN 'user' THEN 'person' ELSE 'agent' END,
      CASE c.owner_kind WHEN 'user' THEN c.owner_id
          ELSE (SELECT a.id FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id) END,
      c.title,
      (SELECT a.id FROM agents a WHERE a.workspace_id = c.workspace_id AND a.builtin AND a.owner_id IS NULL),
      c.scope, c.created_at, c.last_turn_at
  FROM backfill_chats c
  ON CONFLICT (id) DO NOTHING;

  INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, pinned_at, archived_at, created_at, updated_at)
  SELECT c.workspace_id, c.owner_id, s.kind, 'conversation', c.id, s.pinned_at, s.archived_at, s.at, s.at
  FROM backfill_chats c
  CROSS JOIN LATERAL (VALUES ('pin', c.pinned_at, NULL::timestamptz, c.pinned_at), ('archive', NULL, c.archived_at, c.archived_at)) s(kind, pinned_at, archived_at, at)
  WHERE c.owner_kind = 'user' AND s.at IS NOT NULL AND EXISTS (SELECT 1 FROM users u WHERE u.id = c.owner_id)
  ON CONFLICT DO NOTHING;

  CREATE TEMP TABLE backfill_runs ON COMMIT DROP AS
  SELECT r.*,
      EXISTS (SELECT 1 FROM conversations v WHERE v.workspace_id = r.workspace_id AND v.id = r.chat_id) AS in_conversation,
      (r.kind = 'build' AND r.dashboard_id IS NOT NULL AND r.state IN ('running', 'canceling')) AS changing_dashboard
  FROM agent_requests r WHERE NOT EXISTS (SELECT 1 FROM runs n WHERE n.id = r.id);

  ALTER TABLE backfill_runs ADD COLUMN interrupted boolean NOT NULL DEFAULT false;
  UPDATE backfill_runs r SET interrupted = true
  FROM (
      SELECT b.id, row_number() OVER (PARTITION BY b.workspace_id, b.dashboard_id ORDER BY b.created_at DESC, b.id DESC) AS newest
      FROM backfill_runs b WHERE b.changing_dashboard
  ) ranked
  WHERE r.id = ranked.id AND (ranked.newest > 1 OR EXISTS (
      SELECT 1 FROM runs n WHERE n.workspace_id = r.workspace_id AND n.dashboard_id = r.dashboard_id
          AND n.state IN ('running', 'canceling') AND n.kind IN ('build', 'revise')));
  GET DIAGNOSTICS interrupted_runs = ROW_COUNT;
  IF interrupted_runs > 0 THEN
    RAISE NOTICE 'copied % runs as failed because a newer run was changing the same dashboard', interrupted_runs;
  END IF;

  CREATE TEMP TABLE backfill_run_events ON COMMIT DROP AS
  SELECT workspace_id, run_id, row_number() OVER (PARTITION BY run_id ORDER BY at, source, n) AS seq, kind, tool, status, data, at
  FROM (
      SELECT r.workspace_id, r.id AS run_id, 1 AS source, s.n, 'step' AS kind,
          NULLIF(s.step->>'tool', '') AS tool, NULLIF(s.step->>'status', '') AS status,
          s.step - 'tool' - 'status' - 'at' AS data,
          COALESCE((s.step->>'at')::timestamptz, r.started_at, r.created_at) AS at
      FROM backfill_runs r CROSS JOIN LATERAL jsonb_array_elements(r.steps) WITH ORDINALITY s(step, n)
      UNION ALL
      SELECT r.workspace_id, r.id, 2, 0, 'note', NULL, NULL,
          jsonb_build_object('check_failures', r.check_failures),
          COALESCE(r.finished_at, r.started_at, r.created_at)
      FROM backfill_runs r WHERE r.check_failures > 0
      UNION ALL
      SELECT r.workspace_id, r.id, 3, 0, 'state', NULL, NULL,
          jsonb_build_object('state', 'canceling', 'by', jsonb_build_object('kind', r.canceled_by_kind, 'id', r.canceled_by_id, 'name', r.canceled_by_name)),
          r.cancel_requested_at
      FROM backfill_runs r WHERE r.cancel_requested_at IS NOT NULL
  ) events;

  PERFORM run_events_add_partition(month)
  FROM (SELECT DISTINCT date_trunc('month', at AT TIME ZONE 'UTC')::date AS month FROM backfill_run_events) months;

  INSERT INTO runs (id, workspace_id, conversation_id, kind, intent, title, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin, state,
      failure_code, dashboard_id, continues_id, read_restricted, model, effort, input, session, attempt, claim_epoch, lease_until, started_at,
      cancel_requested_at, conclude_requested_at, error, usage, last_event_seq, rerun_of, created_at, finished_at)
  SELECT r.id, r.workspace_id, CASE WHEN r.in_conversation THEN r.chat_id END,
      CASE
          WHEN r.kind = 'investigate' AND r.investigation THEN 'investigate'
          WHEN r.kind = 'investigate' THEN 'ask'
          WHEN r.dashboard_id IS NULL THEN 'build'
          ELSE 'revise'
      END,
      r.intent, r.title,
      CASE r.assigned_kind
          WHEN 'grant' THEN (SELECT a.id FROM agents a WHERE a.workspace_id = r.workspace_id AND a.grant_id = r.assigned_id)
          WHEN 'service_account' THEN (SELECT a.id FROM agents a WHERE a.workspace_id = r.workspace_id AND a.service_account_id = r.assigned_id)
          ELSE COALESCE(
              (SELECT a.id FROM agents a WHERE a.workspace_id = r.workspace_id AND a.id::text = r.scope #>> '{agent,id}'),
              (SELECT a.id FROM agents a WHERE a.workspace_id = r.workspace_id AND a.builtin AND a.owner_id IS NULL))
      END,
      r.requested_by_kind, r.requested_by_id, r.requested_by_name,
      CASE
          WHEN r.trigger = 'mention' THEN 'mention'
          WHEN r.trigger IN ('schedule', 'webhook') OR r.scope #>> '{agent,trigger_id}' IS NOT NULL THEN 'agent'
          ELSE 'person'
      END,
      CASE WHEN r.interrupted THEN 'failed' ELSE r.state END,
      CASE WHEN r.interrupted THEN 'interrupted_by_upgrade' ELSE r.failure_code END,
      r.dashboard_id, r.continues_id, r.read_restricted, r.model, r.effort,
      COALESCE((SELECT jsonb_object_agg(k, v) FROM (VALUES
          ('scope', r.scope),
          ('context', r.context),
          ('window', CASE WHEN r.context_from IS NOT NULL THEN jsonb_build_object('from', r.context_from, 'to', r.context_to) END),
          ('time_zone', to_jsonb(r.time_zone)),
          ('as_of', to_jsonb(r.as_of)),
          ('panel_id', to_jsonb(r.panel_id)),
          ('anchor', r.anchor),
          ('block_id', to_jsonb(r.block_id)),
          ('base_version', to_jsonb(r.base_version)),
          ('subject_observation_id', to_jsonb(r.subject_observation_id)),
          ('continue_note', to_jsonb(r.continue_note)),
          ('extra_calls', to_jsonb(NULLIF(r.extra_calls, 0))),
          ('build_new', CASE WHEN r.build_new THEN 'true'::jsonb END),
          ('origin', to_jsonb(r.origin)),
          ('origin_client', to_jsonb(r.origin_client)),
          ('prompt', CASE WHEN NOT r.in_conversation AND r.comment_id IS NULL AND r.thread_message_id IS NULL THEN to_jsonb(r.prompt) END)
      ) input(k, v) WHERE v IS NOT NULL), '{}'::jsonb),
      (SELECT s.state FROM run_sessions s WHERE s.agent_request_id = r.id ORDER BY s.attempt DESC LIMIT 1),
      r.attempts, r.claim_epoch, r.lease_until, r.started_at, r.cancel_requested_at, r.conclude_requested_at, r.error, r.run_usage,
      COALESCE((SELECT max(e.seq) FROM backfill_run_events e WHERE e.run_id = r.id), 0),
      COALESCE(r.retries_id, r.rerun_of), r.created_at,
      CASE WHEN r.interrupted THEN now() ELSE r.finished_at END
  FROM backfill_runs r
  ON CONFLICT (id) DO NOTHING;

  INSERT INTO run_events (workspace_id, run_id, seq, kind, tool, status, data, at)
  SELECT workspace_id, run_id, seq, kind, tool, status, data, at FROM backfill_run_events
  ON CONFLICT DO NOTHING;

  INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, pinned_at, archived_at, created_at, updated_at)
  SELECT r.workspace_id, r.requested_by_id, s.kind, 'run', r.id, s.pinned_at, s.archived_at, s.at, s.at
  FROM backfill_runs r
  CROSS JOIN LATERAL (VALUES ('pin', r.pinned_at, NULL::timestamptz, r.pinned_at), ('archive', NULL, r.archived_at, r.archived_at)) s(kind, pinned_at, archived_at, at)
  WHERE r.requested_by_kind = 'user' AND s.at IS NOT NULL AND EXISTS (SELECT 1 FROM users u WHERE u.id = r.requested_by_id)
  ON CONFLICT DO NOTHING;

  UPDATE run_tokens t SET run_id = t.agent_request_id
  WHERE t.run_id IS NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = t.agent_request_id);

  UPDATE dashboard_versions v SET run_id = v.agent_request_id
  WHERE v.run_id IS NULL AND v.agent_request_id IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = v.agent_request_id);
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP INDEX IF EXISTS person_state_target_key;
CREATE UNIQUE INDEX person_state_target_key ON person_state USING btree (workspace_id, user_id, kind, target_id);
UPDATE dashboard_versions SET run_id = NULL WHERE run_id IS NOT NULL;
UPDATE run_tokens SET run_id = NULL WHERE run_id IS NOT NULL;
DELETE FROM person_state WHERE kind IN ('pin', 'archive') AND target_kind IN ('conversation', 'run');
DELETE FROM runs;
DELETE FROM conversations;
