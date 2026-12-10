-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
  CREATE TEMP TABLE backfill_observers ON COMMIT DROP AS
  SELECT a.workspace_id, a.id, a.name FROM agents a WHERE a.builtin AND a.owner_id IS NULL;

  CREATE TEMP TABLE backfill_turns ON COMMIT DROP AS
  SELECT n.id, n.workspace_id, n.conversation_id, n.kind, n.state, n.agent_id, n.created_at, n.started_at, n.finished_at,
      r.requested_by_kind, r.requested_by_id, r.requested_by_name, r.requested_by_email, r.origin, r.origin_client, r.prompt, r.context, r.client_id
  FROM runs n JOIN agent_requests r ON r.workspace_id = n.workspace_id AND r.id = n.id
  WHERE n.message_id IS NULL AND n.conversation_id IS NOT NULL AND r.chat_id IS NOT NULL
      AND (n.read_restricted OR NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = n.workspace_id AND a.id::text = n.input #>> '{scope,agent,id}' AND a.owner_id IS NOT NULL));

  INSERT INTO messages (id, workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, author_email, origin, origin_client, body, refs, client_id, created_at)
  SELECT t.id, t.workspace_id, t.conversation_id, 'message', 'sent', t.requested_by_kind, t.requested_by_id, t.requested_by_name, t.requested_by_email,
      t.origin, t.origin_client, t.prompt,
      CASE WHEN t.context IS NOT NULL THEN jsonb_build_object('objects', t.context) ELSE '{}'::jsonb END,
      t.client_id::text, t.created_at
  FROM backfill_turns t
  ON CONFLICT (id) DO NOTHING;

  UPDATE runs n SET message_id = t.id FROM backfill_turns t WHERE n.id = t.id;

  INSERT INTO messages (workspace_id, conversation_id, thread_id, run_id, kind, state, author_kind, author_id, author_name, body, created_at)
  SELECT t.workspace_id, t.conversation_id, t.id, t.id, 'run', 'sent', 'agent', a.id, a.name, '', COALESCE(t.finished_at, t.started_at, t.created_at)
  FROM backfill_turns t
  JOIN agents a ON a.workspace_id = t.workspace_id
      AND a.id = COALESCE(t.agent_id, (SELECT o.id FROM backfill_observers o WHERE o.workspace_id = t.workspace_id))
  WHERE t.kind <> 'ask' AND t.state IN ('succeeded', 'failed', 'canceled')
      AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.run_id = t.id AND m.kind = 'run');

  UPDATE messages root SET last_reply_at = reply.created_at
  FROM backfill_turns t JOIN messages reply ON reply.thread_id = t.id AND reply.run_id = t.id AND reply.kind = 'run'
  WHERE root.id = t.id AND root.last_reply_at IS NULL;

  CREATE TEMP TABLE backfill_threads ON COMMIT DROP AS
  SELECT t.*,
      subject.kind AS subject_kind, subject.id AS subject_id, subject.conversation_id AS private_conversation_id,
      (t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL) AS page,
      (SELECT m.id FROM thread_messages m WHERE m.thread_id = t.id ORDER BY m.created_at, m.id LIMIT 1) AS root_id,
      NULL::uuid AS conversation_id,
      CASE WHEN t.finding_id IS NOT NULL THEN jsonb_build_object('kind', 'answer', 'run_id', f.agent_request_id, 'finding_id', f.id)
          ELSE COALESCE(t.anchor, '{}'::jsonb) || jsonb_strip_nulls(jsonb_build_object('panel_id', t.panel_id, 'block_id', t.block_id, 'annotation_id', t.annotation_id))
      END AS anchor_ref
  FROM threads t
  LEFT JOIN findings f ON f.workspace_id = t.workspace_id AND f.id = t.finding_id
  LEFT JOIN annotations an ON an.workspace_id = t.workspace_id AND an.id = t.annotation_id
  LEFT JOIN conversations run_chat ON run_chat.workspace_id = t.workspace_id
      AND run_chat.id = (SELECT r.chat_id FROM agent_requests r WHERE r.workspace_id = f.workspace_id AND r.id = f.agent_request_id)
  CROSS JOIN LATERAL (SELECT
      CASE
          WHEN t.dashboard_id IS NOT NULL THEN 'dashboard'
          WHEN t.observation_id IS NOT NULL THEN 'observation'
          WHEN t.proposal_id IS NOT NULL THEN 'proposal'
          WHEN an.dashboard_id IS NOT NULL THEN 'dashboard'
          WHEN f.observation_id IS NOT NULL THEN 'observation'
          WHEN COALESCE(f.dashboard_id, f.ask_dashboard_id) IS NOT NULL THEN 'dashboard'
          WHEN run_chat.id IS NOT NULL THEN run_chat.subject_kind
          ELSE 'home'
      END AS kind,
      COALESCE(t.dashboard_id, t.observation_id, t.proposal_id, an.dashboard_id, f.observation_id, f.dashboard_id, f.ask_dashboard_id) AS id,
      CASE WHEN t.finding_id IS NOT NULL AND f.observation_id IS NULL AND COALESCE(f.dashboard_id, f.ask_dashboard_id) IS NULL THEN run_chat.id END AS conversation_id
  ) subject
  WHERE NOT EXISTS (SELECT 1 FROM thread_id_map mp WHERE mp.thread_id = t.id);

  INSERT INTO conversations (workspace_id, subject_kind, dashboard_id, observation_id, proposal_id, visibility, created_at, last_message_at)
  SELECT t.workspace_id, t.subject_kind,
      CASE WHEN t.subject_kind = 'dashboard' THEN t.subject_id END,
      CASE WHEN t.subject_kind = 'observation' THEN t.subject_id END,
      CASE WHEN t.subject_kind = 'proposal' THEN t.subject_id END,
      'shared', min(t.created_at), max(t.updated_at)
  FROM backfill_threads t
  WHERE t.private_conversation_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM conversations c WHERE c.workspace_id = t.workspace_id AND c.visibility = 'shared'
          AND c.subject_kind = t.subject_kind AND COALESCE(c.dashboard_id, c.observation_id, c.proposal_id, c.agent_id) IS NOT DISTINCT FROM t.subject_id)
  GROUP BY t.workspace_id, t.subject_kind, t.subject_id;

  UPDATE backfill_threads t SET conversation_id = COALESCE(t.private_conversation_id,
      (SELECT c.id FROM conversations c WHERE c.workspace_id = t.workspace_id AND c.visibility = 'shared' AND c.subject_kind = t.subject_kind
          AND COALESCE(c.dashboard_id, c.observation_id, c.proposal_id, c.agent_id) IS NOT DISTINCT FROM t.subject_id
       ORDER BY c.created_at, c.id LIMIT 1));

  INSERT INTO messages (id, workspace_id, conversation_id, thread_id, reply_to_id, run_id, kind, state, author_kind, author_id, author_name, author_email,
      origin, origin_client, body, refs, dashboard_id, dashboard_version, resolved_by_version, resolved_at, resolved_by_kind, resolved_by_id,
      resolved_by_name, resolved_run_id, last_reply_at, agent_id, agent_off, client_id, created_at, edited_at)
  SELECT m.id, m.workspace_id, t.conversation_id,
      CASE WHEN t.page OR m.id = t.root_id THEN NULL ELSE t.root_id END,
      m.reply_to_id,
      (SELECT n.id FROM runs n WHERE n.workspace_id = m.workspace_id AND n.id = m.run_id),
      CASE WHEN m.run_id IS NOT NULL THEN 'run' ELSE 'message' END,
      'sent', m.author_kind, m.author_id, m.author_name, m.author_email, m.origin, m.origin_client, m.body,
      COALESCE((SELECT jsonb_object_agg(k, v) FROM (VALUES
          ('mentions', (SELECT jsonb_agg(
              CASE WHEN x.user_id IS NOT NULL THEN jsonb_build_object('kind', 'user', 'id', x.user_id, 'name', x.name)
              ELSE jsonb_strip_nulls(jsonb_build_object('kind', 'agent', 'name', x.name, 'id', (SELECT a.id FROM agents a WHERE a.workspace_id = x.workspace_id AND (
                  (x.agent IS NOT NULL AND a.builtin AND a.owner_id IS NULL) OR a.grant_id = x.agent_grant_id OR a.service_account_id = x.agent_service_account_id))))
              END ORDER BY x.name, x.user_id)
              FROM thread_mentions x WHERE x.workspace_id = m.workspace_id AND x.message_id = m.id)),
          ('anchor', CASE
              WHEN m.id = t.root_id AND NOT t.page AND t.anchor_ref <> '{}'::jsonb THEN t.anchor_ref
              WHEN m.observation_block_id IS NOT NULL THEN jsonb_build_object('block_id', m.observation_block_id)
          END)
      ) refs(k, v) WHERE v IS NOT NULL), '{}'::jsonb),
      CASE WHEN m.id = t.root_id THEN t.dashboard_id END,
      CASE WHEN m.id = t.root_id THEN t.dashboard_version END,
      CASE WHEN m.id = t.root_id THEN t.resolved_by_version END,
      CASE WHEN m.id = t.root_id THEN t.resolved_at END,
      CASE WHEN m.id = t.root_id THEN t.resolved_by_kind END,
      CASE WHEN m.id = t.root_id THEN t.resolved_by_id END,
      CASE WHEN m.id = t.root_id THEN t.resolved_by_name END,
      CASE WHEN m.id = t.root_id THEN (SELECT n.id FROM runs n WHERE n.workspace_id = t.workspace_id AND n.id = t.resolved_run_id) END,
      CASE WHEN m.id = t.root_id THEN t.updated_at END,
      CASE WHEN m.id = t.root_id THEN (SELECT a.id FROM agents a WHERE a.workspace_id = t.workspace_id AND (
          (t.agent_kind = 'builtin' AND a.builtin AND a.owner_id IS NULL)
          OR (t.agent_kind = 'grant' AND a.grant_id = t.agent_id)
          OR (t.agent_kind = 'service_account' AND a.service_account_id = t.agent_id))) END,
      m.id = t.root_id AND t.agent_off,
      m.client_id::text, m.created_at, m.edited_at
  FROM backfill_threads t JOIN thread_messages m ON m.workspace_id = t.workspace_id AND m.thread_id = t.id
  ON CONFLICT (id) DO NOTHING;

  INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id)
  SELECT t.workspace_id, t.id, t.conversation_id, CASE WHEN NOT t.page THEN t.root_id END
  FROM backfill_threads t
  ON CONFLICT (thread_id) DO NOTHING;

  UPDATE runs n SET message_id = m.id, conversation_id = m.conversation_id
  FROM agent_requests r JOIN messages m ON m.workspace_id = r.workspace_id AND m.id = r.thread_message_id
  WHERE n.id = r.id AND n.message_id IS NULL;

  UPDATE runs n SET message_id = mp.message_id, conversation_id = mp.conversation_id
  FROM agent_requests r JOIN thread_id_map mp ON mp.workspace_id = r.workspace_id AND mp.thread_id = r.comment_id
  WHERE n.id = r.id AND n.message_id IS NULL AND r.thread_message_id IS NULL AND n.conversation_id IS DISTINCT FROM mp.conversation_id;

  INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, read_at, created_at, updated_at)
  SELECT r.workspace_id, r.user_id, 'read',
      CASE WHEN mp.message_id IS NULL THEN 'conversation' ELSE 'message' END,
      COALESCE(mp.message_id, mp.conversation_id), r.read_at, r.read_at, r.read_at
  FROM thread_reads r JOIN thread_id_map mp ON mp.workspace_id = r.workspace_id AND mp.thread_id = r.thread_id
  ON CONFLICT DO NOTHING;

  INSERT INTO messages (workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, origin, body, refs,
      due_at, start_attempts, starting_until, model, effort, client_id, created_at, edited_at)
  SELECT q.workspace_id, q.chat_id, 'message', 'queued', c.owner_kind, c.owner_id, q.requested_by_name, q.origin, q.prompt,
      jsonb_build_object('run_kind', q.kind) || CASE WHEN q.context IS NOT NULL THEN jsonb_build_object('objects', q.context) ELSE '{}'::jsonb END,
      q.due_at, q.start_attempts, q.starting_until, q.model, q.effort, q.client_id::text, q.created_at, NULLIF(q.updated_at, q.created_at)
  FROM chat_queued_turns q
  JOIN chats c ON c.workspace_id = q.workspace_id AND c.id = q.chat_id
  WHERE EXISTS (SELECT 1 FROM conversations v WHERE v.workspace_id = q.workspace_id AND v.id = q.chat_id)
      AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.workspace_id = q.workspace_id AND m.author_kind = c.owner_kind
          AND m.author_id = c.owner_id AND m.client_id = q.client_id::text);
END
$$;
-- +goose StatementEnd

-- +goose Down
UPDATE runs n SET message_id = NULL,
    conversation_id = (SELECT v.id FROM agent_requests r JOIN conversations v ON v.workspace_id = r.workspace_id AND v.id = r.chat_id AND v.visibility = 'private' WHERE r.id = n.id)
WHERE n.message_id IS NOT NULL OR n.conversation_id IN (SELECT id FROM conversations WHERE visibility = 'shared');
DELETE FROM thread_id_map;
DELETE FROM person_state WHERE kind = 'read' AND target_kind IN ('message', 'conversation');
DELETE FROM messages;
DELETE FROM conversations WHERE visibility = 'shared';
