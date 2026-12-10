-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
  CREATE TEMP TABLE backfill_observers ON COMMIT DROP AS
  SELECT a.workspace_id, a.id FROM agents a WHERE a.builtin AND a.owner_id IS NULL;

  INSERT INTO runs (id, workspace_id, kind, intent, title, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin, state,
      dashboard_id, input, created_at, started_at, finished_at)
  SELECT f.id, f.workspace_id, 'ask', 'ask', left(f.title, 120), o.id, f.created_by_kind, f.created_by_id, f.created_by_name, 'system', 'succeeded',
      f.dashboard_id,
      COALESCE((SELECT jsonb_object_agg(k, v) FROM (VALUES
          ('anchor', CASE WHEN f.annotation_id IS NOT NULL THEN jsonb_build_object('annotation_id', f.annotation_id) END),
          ('ask_dashboard_id', to_jsonb(f.ask_dashboard_id)),
          ('subject_observation_id', to_jsonb(f.observation_id)),
          ('origin', to_jsonb(f.origin)),
          ('origin_client', to_jsonb(f.origin_client))
      ) input(k, v) WHERE v IS NOT NULL), '{}'::jsonb),
      f.created_at, f.created_at, f.created_at
  FROM findings f LEFT JOIN backfill_observers o ON o.workspace_id = f.workspace_id
  WHERE f.agent_request_id IS NULL
  ON CONFLICT (id) DO NOTHING;

  CREATE TEMP TABLE backfill_findings ON COMMIT DROP AS
  SELECT f.*, COALESCE(f.agent_request_id, f.id) AS run_id FROM findings f;

  CREATE TEMP TABLE backfill_outputs ON COMMIT DROP AS
  SELECT f.workspace_id, f.run_id, 1 AS ord, 'answer' AS kind, NULL::text AS ref_kind, NULL::uuid AS ref_id, NULL::integer AS ref_version,
      (SELECT jsonb_object_agg(key, value) FROM jsonb_each(to_jsonb(f) - ARRAY['id', 'agent_request_id', 'run_id', 'workspace_id', 'dashboard_id', 'annotation_id',
          'observation_id', 'ask_dashboard_id', 'folder_id', 'kept_at', 'created_by_kind', 'created_by_id', 'created_by_name', 'created_at', 'origin', 'origin_client'])
       WHERE value <> 'null'::jsonb) || jsonb_build_object('finding_id', f.id) AS body,
      NULL::uuid AS placed_by_id, f.created_at, f.created_at AS updated_at, ''::text AS tiebreak
  FROM backfill_findings f
  WHERE NOT EXISTS (SELECT 1 FROM run_outputs x WHERE x.run_id = f.run_id AND x.kind = 'answer')
  UNION ALL
  SELECT b.workspace_id, b.agent_request_id, 2, 'draft', CASE WHEN b.dashboard_id IS NOT NULL THEN 'dashboard' END, b.dashboard_id, b.base_version,
      (SELECT jsonb_object_agg(k, v) FROM (VALUES
          ('spec', b.spec), ('base_version', to_jsonb(b.base_version)), ('unverified', b.unverified), ('summary', to_jsonb(b.summary)),
          ('saves', to_jsonb(b.saves)), ('panels', to_jsonb(b.panels)), ('planned_panels', to_jsonb(b.planned_panels)), ('folder_id', to_jsonb(b.folder_id))
      ) draft(k, v) WHERE v IS NOT NULL),
      NULL, b.created_at, b.updated_at, ''
  FROM agent_request_builds b
  WHERE NOT EXISTS (SELECT 1 FROM run_outputs x WHERE x.run_id = b.agent_request_id AND x.kind = 'draft')
  UNION ALL
  SELECT p.workspace_id, p.agent_request_id, 3, 'placement',
      CASE WHEN p.dashboard_id IS NOT NULL THEN 'dashboard' ELSE 'observation' END,
      COALESCE(p.dashboard_id, p.observation_id), p.dashboard_version,
      jsonb_strip_nulls(jsonb_build_object('pin_id', p.id, 'evidence_id', p.evidence_id, 'block_id', p.block_id)),
      p.pinned_by_id, p.pinned_at, p.pinned_at, p.id::text
  FROM evidence_pins p
  WHERE NOT EXISTS (SELECT 1 FROM run_outputs x WHERE x.run_id = p.agent_request_id AND x.kind = 'placement' AND x.body->>'pin_id' = p.id::text);

  INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, ref_version, body, placed_by_id, created_at, updated_at)
  SELECT o.workspace_id, o.run_id,
      COALESCE((SELECT max(x.seq) FROM run_outputs x WHERE x.run_id = o.run_id), 0) + row_number() OVER (PARTITION BY o.run_id ORDER BY o.ord, o.created_at, o.tiebreak),
      o.kind, o.ref_kind, o.ref_id, o.ref_version, o.body, o.placed_by_id, o.created_at, o.updated_at
  FROM backfill_outputs o
  WHERE EXISTS (SELECT 1 FROM runs n WHERE n.workspace_id = o.workspace_id AND n.id = o.run_id);

  INSERT INTO observation_blocks (workspace_id, observation_id, kind, position, body, run_id, created_by_kind, created_by_id, created_by_name,
      origin, origin_client, created_at, updated_at)
  SELECT f.workspace_id, f.observation_id, 'run',
      (SELECT COALESCE(max(b.position), -1) FROM observation_blocks b WHERE b.observation_id = f.observation_id)
          + row_number() OVER (PARTITION BY f.observation_id ORDER BY f.kept_at, f.id),
      jsonb_build_object('run_id', f.run_id),
      (SELECT r.id FROM agent_requests r WHERE r.workspace_id = f.workspace_id AND r.id = f.run_id),
      f.created_by_kind, f.created_by_id, f.created_by_name, f.origin, f.origin_client, f.kept_at, f.kept_at
  FROM backfill_findings f
  WHERE f.kept_at IS NOT NULL AND f.observation_id IS NOT NULL
      AND NOT EXISTS (SELECT 1 FROM observation_blocks b WHERE b.workspace_id = f.workspace_id AND b.observation_id = f.observation_id AND b.kind = 'run'
          AND (b.run_id = f.run_id OR b.body->>'run_id' = f.run_id::text));

  UPDATE activity a SET run_id = f.run_id
  FROM backfill_findings f
  WHERE a.workspace_id = f.workspace_id AND a.finding_id = f.id AND a.run_id IS NULL;

  UPDATE messages m SET refs = jsonb_set(m.refs, '{anchor,run_id}', to_jsonb(f.run_id))
  FROM backfill_findings f
  WHERE m.workspace_id = f.workspace_id AND m.refs #>> '{anchor,kind}' = 'answer' AND m.refs #>> '{anchor,finding_id}' = f.id::text
      AND m.refs #>> '{anchor,run_id}' IS NULL;

  UPDATE runs n SET applies_run_id = f.run_id
  FROM agent_requests r JOIN backfill_findings f ON f.workspace_id = r.workspace_id AND f.id = r.applies_finding_id
  WHERE n.workspace_id = r.workspace_id AND n.id = r.id AND n.applies_run_id IS NULL;

  INSERT INTO conversations (workspace_id, subject_kind, agent_id, visibility, responder_id, created_at, last_message_at)
  SELECT a.workspace_id, 'agent', a.id, 'shared', a.id, a.created_at, a.created_at
  FROM agents a
  WHERE a.builtin AND a.owner_id IS NOT NULL
      AND NOT EXISTS (SELECT 1 FROM conversations c WHERE c.workspace_id = a.workspace_id AND c.visibility = 'shared' AND c.subject_kind = 'agent' AND c.agent_id = a.id);

  CREATE TEMP TABLE backfill_wakes ON COMMIT DROP AS
  SELECT gen_random_uuid() AS message_id, n.id AS run_id, n.workspace_id, n.conversation_id AS chat_id, c.id AS conversation_id,
      a.id AS agent_id, a.name AS agent_name, n.requested_by_kind, n.requested_by_id, n.requested_by_name, n.state, n.created_at, n.started_at, n.finished_at,
      fr.id AS firing_id, fr.trigger_id, fr.trigger_kind, fr.hop, fr.fired_at, COALESCE(NULLIF(fr.summary, ''), NULLIF(fr.reason, '')) AS wake_text
  FROM runs n
  JOIN agents a ON a.workspace_id = n.workspace_id AND a.id::text = n.input #>> '{scope,agent,id}' AND a.builtin AND a.owner_id IS NOT NULL
  JOIN conversations c ON c.workspace_id = a.workspace_id AND c.visibility = 'shared' AND c.subject_kind = 'agent' AND c.agent_id = a.id
  LEFT JOIN LATERAL (SELECT x.* FROM agent_trigger_firings x WHERE x.workspace_id = n.workspace_id AND x.run_id = n.id ORDER BY x.fired_at DESC, x.id LIMIT 1) fr ON true
  WHERE n.conversation_id IS DISTINCT FROM c.id;

  INSERT INTO messages (id, workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, body, refs, created_at)
  SELECT w.message_id, w.workspace_id, w.conversation_id,
      CASE WHEN w.firing_id IS NOT NULL THEN 'wake' ELSE 'system' END, 'sent',
      CASE WHEN w.firing_id IS NOT NULL THEN 'agent' ELSE w.requested_by_kind END,
      CASE WHEN w.firing_id IS NOT NULL THEN w.agent_id ELSE w.requested_by_id END,
      CASE WHEN w.firing_id IS NOT NULL THEN w.agent_name ELSE w.requested_by_name END,
      CASE WHEN w.firing_id IS NOT NULL THEN left(COALESCE(w.wake_text, 'Woken by its ' || w.trigger_kind || ' trigger'), 4000)
          ELSE left('Run now by ' || w.requested_by_name, 4000) END,
      CASE WHEN w.firing_id IS NOT NULL THEN jsonb_build_object('wake', jsonb_build_object('firing_id', w.firing_id, 'trigger_id', w.trigger_id, 'trigger_kind', w.trigger_kind, 'hop', w.hop))
          ELSE '{}'::jsonb END,
      COALESCE(w.fired_at, w.created_at)
  FROM backfill_wakes w;

  UPDATE runs n SET conversation_id = w.conversation_id, message_id = w.message_id
  FROM backfill_wakes w WHERE n.id = w.run_id;

  UPDATE agent_trigger_firings fr SET message_id = w.message_id
  FROM backfill_wakes w WHERE fr.id = w.firing_id AND fr.message_id IS NULL;

  INSERT INTO messages (workspace_id, conversation_id, thread_id, run_id, kind, state, author_kind, author_id, author_name, body, created_at)
  SELECT w.workspace_id, w.conversation_id, w.message_id, w.run_id, 'run', 'sent', 'agent', w.agent_id, w.agent_name, '',
      COALESCE(w.finished_at, w.started_at, w.created_at)
  FROM backfill_wakes w
  WHERE w.state IN ('succeeded', 'failed', 'canceled');

  UPDATE messages root SET last_reply_at = reply.created_at
  FROM backfill_wakes w JOIN messages reply ON reply.thread_id = w.message_id AND reply.run_id = w.run_id AND reply.kind = 'run'
  WHERE root.id = w.message_id;

  UPDATE conversations c SET last_message_at = latest.at
  FROM (SELECT m.conversation_id, max(m.created_at) AS at FROM messages m JOIN backfill_wakes w ON w.conversation_id = m.conversation_id GROUP BY m.conversation_id) latest
  WHERE c.id = latest.conversation_id AND c.last_message_at < latest.at;

  INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, archived_at, created_at, updated_at)
  SELECT DISTINCT ON (c.id) c.workspace_id, c.owner_id, 'archive', 'conversation', c.id, w.created_at, w.created_at, w.created_at
  FROM backfill_wakes w
  JOIN conversations c ON c.workspace_id = w.workspace_id AND c.id = w.chat_id AND c.visibility = 'private' AND c.owner_kind = 'person'
  WHERE NOT EXISTS (SELECT 1 FROM agent_requests r WHERE r.workspace_id = c.workspace_id AND r.chat_id = c.id AND r.id <> w.run_id)
      AND NOT EXISTS (SELECT 1 FROM chat_queued_turns q WHERE q.workspace_id = c.workspace_id AND q.chat_id = c.id)
  ORDER BY c.id
  ON CONFLICT (workspace_id, user_id, kind, target_id) DO NOTHING;
END
$$;
-- +goose StatementEnd

-- +goose Down
UPDATE agent_trigger_firings SET message_id = NULL WHERE message_id IS NOT NULL;
DELETE FROM messages WHERE kind IN ('wake', 'system') OR conversation_id IN (SELECT id FROM conversations WHERE subject_kind = 'agent');
DELETE FROM conversations WHERE subject_kind = 'agent' AND visibility = 'shared';
UPDATE runs SET applies_run_id = NULL WHERE applies_run_id IS NOT NULL;
DELETE FROM observation_blocks b WHERE b.kind = 'run' AND b.run_id IS NULL AND EXISTS (SELECT 1 FROM findings f WHERE f.agent_request_id IS NULL AND b.body->>'run_id' = f.id::text);
DELETE FROM run_outputs;
DELETE FROM runs n WHERE EXISTS (SELECT 1 FROM findings f WHERE f.agent_request_id IS NULL AND f.id = n.id);
