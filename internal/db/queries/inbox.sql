-- The horizon and the scan must share this statement's snapshot; never move the horizon into a function or another query.
-- name: ListInbox :many
SELECT sqlc.embed(a),
       coalesce(n.reason, '')::text AS reason,
       coalesce(st.unread, ic.user_id IS NULL OR (a.xid, a.seq) > (ic.read_xid, ic.read_seq))::boolean AS unread,
       coalesce(st.done, false)::boolean AS done
FROM activity a
CROSS JOIN LATERAL (SELECT inbox_reason(a, @reader_id::uuid, @editable::uuid[], @repair_prefix::text) AS reason OFFSET 0) n
LEFT JOIN person_state ic ON ic.kind = 'inbox_cursor' AND ic.user_id = @reader_id::uuid
LEFT JOIN person_state st ON st.kind = 'inbox_item' AND st.user_id = @reader_id::uuid AND st.seq = a.seq
WHERE NOT inbox_superseded(a, @reader_id::uuid)
  AND (a.type NOT IN ('thread.mentioned', 'thread.replied') OR a.data->>'message_id' IS NULL
    OR EXISTS (SELECT 1 FROM messages m WHERE m.id = (a.data->>'message_id')::uuid AND m.kind IN ('message', 'run') AND m.state = 'sent'))
  AND a.xid < pg_snapshot_xmin(pg_current_snapshot())
  AND a.created_at >= now() - interval '30 days'
  AND (a.folder_id = ANY(@folders::uuid[])
    OR (a.folder_id IS NULL AND (@admin::boolean OR (a.actor_kind = @reader_kind::text AND a.actor_id = @reader_id::uuid))))
  AND (@everything::boolean OR a.type IN ('proposal.opened', 'observation.block_added', 'thread.mentioned', 'thread.replied', 'run.failed', 'run.succeeded', 'proposal.merged', 'proposal.discarded', 'access_request.opened', 'datasource_access.requested', 'saved_agent.woke', 'saved_agent.wake_refused', 'saved_agent.found'))
  AND (CASE WHEN @everything::boolean
         THEN n.reason IS NOT NULL OR NOT (a.actor_kind = @reader_kind::text AND a.actor_id = @reader_id::uuid)
         ELSE n.reason = ANY(@reasons::text[])
       END)
  AND coalesce(st.done, false) = @done::boolean
  AND (NOT @unread_only::boolean OR coalesce(st.unread, ic.user_id IS NULL OR (a.xid, a.seq) > (ic.read_xid, ic.read_seq)))
  AND (NOT @has_cursor::boolean OR (a.xid, a.seq) < (@cursor_xid::xid8, @cursor_seq::bigint))
ORDER BY a.xid DESC, a.seq DESC
LIMIT @row_limit;

-- The horizon and the scan must share this statement's snapshot; never move the horizon into a function or another query.
-- name: InboxUnreadCount :one
SELECT count(*)::int
FROM (
  SELECT 1
  FROM activity a
  CROSS JOIN LATERAL (SELECT inbox_reason(a, @reader_id::uuid, @editable::uuid[], @repair_prefix::text) AS reason) n
  LEFT JOIN person_state ic ON ic.kind = 'inbox_cursor' AND ic.user_id = @reader_id::uuid
  LEFT JOIN person_state st ON st.kind = 'inbox_item' AND st.user_id = @reader_id::uuid AND st.seq = a.seq
  WHERE NOT inbox_superseded(a, @reader_id::uuid)
    AND (a.type NOT IN ('thread.mentioned', 'thread.replied') OR a.data->>'message_id' IS NULL
      OR EXISTS (SELECT 1 FROM messages m WHERE m.id = (a.data->>'message_id')::uuid AND m.kind IN ('message', 'run') AND m.state = 'sent'))
    AND a.xid < pg_snapshot_xmin(pg_current_snapshot())
    AND a.created_at >= now() - interval '30 days'
    AND (a.folder_id = ANY(@folders::uuid[])
      OR (a.folder_id IS NULL AND (@admin::boolean OR (a.actor_kind = @reader_kind::text AND a.actor_id = @reader_id::uuid))))
    AND a.type IN ('proposal.opened', 'observation.block_added', 'thread.mentioned', 'thread.replied', 'run.failed', 'run.succeeded', 'proposal.merged', 'proposal.discarded', 'access_request.opened', 'datasource_access.requested', 'saved_agent.woke', 'saved_agent.wake_refused', 'saved_agent.found')
    AND n.reason IS NOT NULL
    AND NOT coalesce(st.done, false)
    AND coalesce(st.unread, ic.user_id IS NULL OR (a.xid, a.seq) > (ic.read_xid, ic.read_seq))
  LIMIT 101
) unread;

-- name: InboxObjectTitles :many
SELECT 'dashboard'::text AS kind, d.id AS id, d.title AS title FROM dashboards d
WHERE d.id = ANY(@dashboard_ids::uuid[]) AND (@admin::boolean OR d.folder_id = ANY(@folders::uuid[]))
UNION ALL
SELECT 'observation', o.id, o.title FROM observations o
WHERE o.id = ANY(@observation_ids::uuid[]) AND (@admin::boolean OR o.folder_id = ANY(@folders::uuid[]))
UNION ALL
SELECT 'proposal', p.id, p.title FROM proposals p JOIN dashboards d ON d.id = p.dashboard_id
WHERE p.id = ANY(@proposal_ids::uuid[]) AND (@admin::boolean OR d.folder_id = ANY(@folders::uuid[]));

-- name: InboxThreadTexts :many
SELECT m.id, m.body, q.body AS question
FROM messages m
JOIN conversations c ON c.id = m.conversation_id
LEFT JOIN messages root ON root.id = coalesce(m.thread_id, m.id)
LEFT JOIN run_rows r ON r.id = m.run_id
LEFT JOIN messages q ON q.id = r.thread_message_id AND q.conversation_id = m.conversation_id
  AND (q.thread_id IS NOT DISTINCT FROM m.thread_id OR q.id = m.thread_id OR q.thread_id = m.id)
WHERE m.id = ANY(@ids::uuid[])
  AND m.kind IN ('message', 'run') AND m.state = 'sent'
  AND message_thread_id(m.id, m.conversation_id, m.thread_id) IS NOT NULL
  AND (@admin::boolean OR (c.visibility = 'shared'
    AND coalesce(root.refs #>> '{anchor,kind}', '') <> 'answer' AND root.refs #> '{anchor,finding_id}' IS NULL
    AND coalesce(
    (SELECT d.folder_id FROM dashboards d WHERE d.id = c.dashboard_id),
    (SELECT o.folder_id FROM observations o WHERE o.id = c.observation_id),
    (SELECT d.folder_id FROM proposals p JOIN dashboards d ON d.id = p.dashboard_id WHERE p.id = c.proposal_id),
    (SELECT f.id FROM folders f WHERE f.general AND c.subject_kind = 'home')
  ) = ANY(@folders::uuid[])));

-- name: InboxPlaces :many
SELECT mp.thread_id AS id, mp.conversation_id, mp.thread_id AS thread_id
FROM thread_id_map mp
JOIN conversations c ON c.id = mp.conversation_id
WHERE mp.thread_id = ANY(@thread_ids::uuid[])
  AND (c.visibility = 'shared' OR (c.owner_kind = 'person' AND c.owner_id = @reader_id::uuid))
UNION ALL
SELECT r.id, r.conversation_id,
  coalesce((SELECT mp.thread_id FROM thread_id_map mp WHERE mp.message_id = r.thread_id), r.thread_id)::uuid
FROM runs r
JOIN conversations c ON c.id = r.conversation_id
WHERE r.id = ANY(@run_ids::uuid[])
  AND (c.visibility = 'shared' OR (c.owner_kind = 'person' AND c.owner_id = @reader_id::uuid));

-- name: InboxRunTexts :many
SELECT r.id, coalesce(r.error, '')::text AS error, r.prompt, r.dashboard_id, r.subject_observation_id, r.observation_id, r.thread_message_id, r.trigger FROM run_rows r WHERE r.id = ANY(@ids::uuid[]);

-- name: InboxProposalCloseReasons :many
SELECT p.id, p.close_reason::text AS close_reason FROM proposals p WHERE p.id = ANY(@ids::uuid[]) AND p.close_reason IS NOT NULL;

-- name: InboxAccessRequestNotes :many
SELECT r.id, r.note FROM access_requests r WHERE r.id = ANY(@ids::uuid[]);
