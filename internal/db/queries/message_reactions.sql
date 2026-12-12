-- name: GetMessageForReaction :one
SELECT m.id, m.conversation_id, m.thread_id,
  (m.kind IN ('message', 'run') AND message_thread_id(m.id, m.conversation_id, m.thread_id) IS NOT NULL)::boolean AS in_thread,
  (m.id = message_thread_id(m.id, m.conversation_id, m.thread_id) OR COALESCE(m.legacy_thread_id = message_thread_id(m.id, m.conversation_id, m.thread_id), false))::boolean AS is_root,
  ch.owner_kind AS chat_owner_kind, ch.owner_id AS chat_owner_id,
  (ch.id IS NOT NULL AND ch.archived_at IS NULL)::boolean AS open_chat,
  (ag.id IS NOT NULL)::boolean AS in_agent_chat,
  ag.owner_kind AS agent_owner_kind, ag.owner_id AS agent_owner_id, ag.observation_id AS agent_observation_id
FROM messages m
LEFT JOIN chat_rows ch ON ch.id = m.conversation_id
LEFT JOIN conversations c ON c.id = m.conversation_id AND c.subject_kind = 'agent'
LEFT JOIN agents ag ON ag.id = c.agent_id
WHERE m.id = @id AND m.state = 'sent';

-- name: LockReactedMessage :one
SELECT id FROM messages WHERE id = @id AND state = 'sent' FOR NO KEY UPDATE;

-- name: ReactingAgentOfRun :one
SELECT a.id, a.name,
  coalesce(r.conversation_id, (SELECT m.conversation_id FROM messages m
    WHERE m.id = coalesce((r.input ->> 'thread_message_id')::uuid, (r.input ->> 'comment_id')::uuid)))::uuid AS conversation_id,
  coalesce(r.message_id, (r.input ->> 'thread_message_id')::uuid, (r.input ->> 'comment_id')::uuid)::uuid AS asked_message_id
FROM runs r
JOIN agents a ON a.id = coalesce(r.agent_id, (SELECT b.id FROM agents b WHERE b.builtin AND b.owner_id IS NULL))
WHERE r.id = @id;

-- name: AgentName :one
SELECT name FROM agents WHERE id = @id;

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
