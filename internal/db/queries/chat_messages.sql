-- name: ListChatMessages :many
SELECT m.id, m.kind, m.author_kind, m.author_id, m.author_name, m.origin, m.origin_client,
  m.body, m.refs, m.created_at, m.edited_at, m.digest, m.resolved_at, m.last_reply_at,
  (m.run_id IS NOT NULL)::boolean AS written_by_run,
  (SELECT count(*) FROM messages x WHERE x.thread_id = m.id AND x.state = 'sent')::integer AS replies,
  (SELECT count(*) FROM messages t WHERE t.conversation_id = m.conversation_id AND t.thread_id IS NULL AND t.state = 'sent')::integer AS total,
  run.id AS run_id, COALESCE(run.kind, '')::text AS run_kind, COALESCE(run.state, '')::text AS run_state,
  COALESCE(run.assigned_kind, '')::text AS run_assigned_kind
FROM messages m
LEFT JOIN LATERAL (
  SELECT r.id, r.kind, r.state,
    CASE WHEN a.grant_id IS NOT NULL THEN 'grant' WHEN a.service_account_id IS NOT NULL THEN 'service_account'
      WHEN r.agent_id IS NULL OR a.builtin OR a.owner_id IS NOT NULL THEN 'builtin' ELSE '' END AS assigned_kind
  FROM runs r
  LEFT JOIN agents a ON a.id = r.agent_id
  WHERE r.id = m.run_id OR (m.run_id IS NULL AND r.message_id = m.id)
  ORDER BY r.created_at DESC, r.id DESC
  LIMIT 1
) run ON true
WHERE m.conversation_id = @conversation_id::uuid AND m.thread_id IS NULL AND m.state = 'sent'
  AND (sqlc.narg('before_at')::timestamptz IS NULL OR (m.created_at, m.id) < (sqlc.narg('before_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY m.created_at DESC, m.id DESC
LIMIT @row_limit::int;

-- name: GetPostConversation :one
SELECT id, visibility, subject_kind, dashboard_id, observation_id, proposal_id, agent_id
FROM conversations
WHERE id = @id;

-- name: GetMessagePlace :one
SELECT conversation_id, thread_id FROM messages WHERE id = @id AND state = 'sent';

-- name: GetThreadRootInChat :one
SELECT COALESCE(m.thread_id, m.id)::uuid AS root_id FROM messages m
WHERE m.id = @message_id AND m.conversation_id = @conversation_id
  AND m.kind IN ('message', 'run') AND m.state = 'sent'
  AND EXISTS (
    SELECT 1 FROM messages r
    WHERE r.id = COALESCE(m.thread_id, m.id) AND r.conversation_id = m.conversation_id
      AND r.thread_id IS NULL AND r.state = 'sent'
  );

-- name: GetThreadIDOfRoot :one
SELECT thread_id FROM thread_id_map WHERE message_id = @message_id;

-- name: ListOneThreadMessageIDs :many
SELECT m.id, m.created_at
FROM thread_message_ids(@thread_id::uuid) AS tm(id)
JOIN messages m ON m.id = tm.id AND m.kind IN ('message', 'run') AND m.state = 'sent'
WHERE sqlc.narg('cursor_created_at')::timestamptz IS NULL
  OR (m.created_at, m.id) > (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid)
ORDER BY m.created_at, m.id
LIMIT @row_limit::int;
