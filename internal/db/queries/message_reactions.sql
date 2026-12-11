-- name: GetMessageForReaction :one
SELECT m.id, m.conversation_id, m.thread_id,
  EXISTS (SELECT 1 FROM thread_messages tm WHERE tm.id = m.id)::boolean AS in_thread,
  ch.owner_kind AS chat_owner_kind, ch.owner_id AS chat_owner_id,
  (ch.id IS NOT NULL AND ch.archived_at IS NULL)::boolean AS open_chat
FROM messages m
LEFT JOIN chat_rows ch ON ch.id = m.conversation_id
WHERE m.id = @id AND m.state = 'sent';

-- name: LockReactedMessage :one
SELECT id FROM messages WHERE id = @id AND state = 'sent' FOR NO KEY UPDATE;

-- name: ReactingAgentOfRun :one
SELECT a.id, a.name, r.created_at,
  coalesce(r.conversation_id, (SELECT m.conversation_id FROM messages m
    WHERE m.id = coalesce((r.input ->> 'thread_message_id')::uuid, (r.input ->> 'comment_id')::uuid)))::uuid AS conversation_id
FROM runs r
JOIN agents a ON a.id = coalesce(r.agent_id, (SELECT b.id FROM agents b WHERE b.builtin AND b.owner_id IS NULL))
WHERE r.id = @id;

-- name: AgentName :one
SELECT name FROM agents WHERE id = @id;

-- name: LockRunReactions :exec
SELECT pg_advisory_xact_lock(hashtextextended('reactions:' || CAST(@run_id::uuid AS text), 0));

-- name: CountRunReactions :one
SELECT count(*) FROM message_reactions x
JOIN messages m ON m.id = x.message_id
WHERE x.actor_kind = 'agent' AND x.actor_id = @agent_id::uuid
  AND m.conversation_id = @conversation_id::uuid AND x.created_at >= @since::timestamptz;

-- name: MessageEmojis :many
SELECT DISTINCT emoji FROM message_reactions WHERE message_id = @message_id;

-- name: InsertReaction :execrows
INSERT INTO message_reactions (message_id, actor_kind, actor_id, actor_name, emoji)
VALUES (@message_id, @actor_kind, @actor_id, @actor_name, @emoji)
ON CONFLICT (message_id, actor_kind, actor_id, emoji) DO NOTHING;

-- name: DeleteReaction :execrows
DELETE FROM message_reactions
WHERE message_id = @message_id AND actor_kind = @actor_kind AND actor_id = @actor_id AND emoji = @emoji;

-- name: ListReactions :many
SELECT message_id, emoji, actor_kind, actor_id, actor_name, created_at
FROM message_reactions
WHERE message_id = ANY(@message_ids::uuid[])
ORDER BY message_id, created_at, emoji, actor_kind, actor_id;
