-- name: GetConversationCard :one
SELECT c.id, c.subject_kind, c.dashboard_id, c.observation_id, c.proposal_id, c.agent_id, c.visibility, c.owner_kind, c.owner_id,
  c.title, c.last_message_at,
  (SELECT count(*) FROM thread_id_map mp
    JOIN messages r ON r.id = mp.message_id AND r.conversation_id = mp.conversation_id
    WHERE mp.conversation_id = c.id AND r.thread_id IS NULL AND r.state = 'sent' AND r.resolved_at IS NULL)::integer AS open_threads
FROM conversations c
WHERE c.id = @id;

-- name: ListConversationThreadCards :many
SELECT m.id, m.body, m.digest, m.resolved_at
FROM thread_id_map mp
JOIN messages m ON m.id = mp.message_id AND m.conversation_id = mp.conversation_id
WHERE mp.conversation_id = @conversation_id::uuid AND m.thread_id IS NULL AND m.state = 'sent'
ORDER BY coalesce(m.last_reply_at, m.created_at) DESC, m.id DESC
LIMIT @row_limit::int;

-- name: GetThreadCard :one
SELECT m.id, m.conversation_id, m.body, m.refs, m.digest, m.resolved_at,
  m.dashboard_id, m.dashboard_version,
  (SELECT count(*) FROM messages x WHERE x.thread_id = m.id AND x.state = 'sent')::integer AS replies
FROM messages m
WHERE m.id = @id AND m.thread_id IS NULL AND m.state = 'sent'
  AND EXISTS (SELECT 1 FROM thread_id_map mp WHERE mp.message_id = m.id AND mp.conversation_id = m.conversation_id);
