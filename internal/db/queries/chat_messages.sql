-- name: ListChatMessages :many
SELECT m.id, m.kind, m.author_kind, m.author_id, m.author_name, m.origin, m.origin_client,
  m.body, m.refs, m.created_at, m.edited_at, m.digest, m.resolved_at, m.last_reply_at,
  (m.run_id IS NOT NULL)::boolean AS written_by_run,
  (SELECT count(*) FROM messages x WHERE x.thread_id = m.id AND x.state = 'sent')::integer AS replies,
  (SELECT count(*) FROM messages t WHERE t.conversation_id = m.conversation_id AND t.thread_id IS NULL AND t.state = 'sent')::integer AS total,
  run.id AS run_id, COALESCE(run.kind, '')::text AS run_kind, COALESCE(run.state, '')::text AS run_state
FROM messages m
LEFT JOIN LATERAL (
  SELECT r.id, r.kind, r.state
  FROM runs r
  WHERE r.id = m.run_id OR (m.run_id IS NULL AND r.message_id = m.id)
  ORDER BY r.created_at DESC, r.id DESC
  LIMIT 1
) run ON true
WHERE m.conversation_id = @conversation_id::uuid AND m.thread_id IS NULL AND m.state = 'sent'
  AND (sqlc.narg('before_at')::timestamptz IS NULL OR (m.created_at, m.id) < (sqlc.narg('before_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY m.created_at DESC, m.id DESC
LIMIT @row_limit::int;

-- name: GetPostConversation :one
SELECT id, visibility, subject_kind, dashboard_id, observation_id, proposal_id, agent_id, responder_id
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
SELECT thread_id FROM thread_homes WHERE message_id = @message_id;

-- name: ListThreadRootMessages :many
SELECT thread_id, message_id::uuid AS message_id FROM thread_homes WHERE thread_id = ANY(@thread_ids::uuid[]) AND message_id IS NOT NULL;

-- name: ListOneThreadMessageIDs :many
SELECT m.id, m.created_at
FROM thread_message_ids(@thread_id::uuid) AS tm(id)
JOIN messages m ON m.id = tm.id AND m.kind IN ('message', 'run') AND m.state = 'sent'
WHERE sqlc.narg('cursor_created_at')::timestamptz IS NULL
  OR (m.created_at, m.id) > (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid)
ORDER BY m.created_at, m.id
LIMIT @row_limit::int;

-- name: ListThreadParticipants :many
SELECT p.root_id::uuid AS root_id, p.kind::text AS kind, p.id::uuid AS id, p.name::text AS name, p.agent_kind::text AS agent_kind, p.client::text AS client
FROM (
  SELECT g.root_id, g.kind, g.id, g.name, g.agent_kind, g.client,
    row_number() OVER (PARTITION BY g.root_id ORDER BY g.first_at, g.kind, g.id) AS position
  FROM (
    SELECT w.root_id, w.kind, w.id, min(w.created_at) AS first_at,
      (array_agg(w.name ORDER BY w.created_at DESC, w.message_id DESC))[1] AS name,
      coalesce(max(w.agent_kind), '')::text AS agent_kind,
      coalesce((array_agg(w.client ORDER BY w.created_at DESC, w.message_id DESC) FILTER (WHERE w.client IS NOT NULL))[1], '')::text AS client
    FROM unnest(@root_ids::uuid[]) AS r(id)
    CROSS JOIN LATERAL (
      SELECT COALESCE(m.thread_id, m.message_id) AS root_id, m.message_id, m.created_at,
        (CASE WHEN ra.run_id IS NOT NULL THEN 'agent' ELSE m.author_kind END)::text AS kind,
        (CASE WHEN ra.run_id IS NOT NULL THEN ra.agent_id ELSE m.author_id END)::uuid AS id,
        coalesce(ra.name, ai.name, m.author_name)::text AS name,
        coalesce(ra.kind, ai.kind)::text AS agent_kind,
        m.origin_client AS client
      FROM (
        SELECT x.id AS message_id, x.thread_id, x.created_at, x.author_kind, x.author_id, x.author_name, x.origin_client, x.run_id
        FROM messages x
        WHERE x.conversation_id = @conversation_id AND (x.id = r.id OR x.thread_id = r.id)
          AND x.state = 'sent' AND x.kind IN ('message', 'run')
        ORDER BY x.created_at DESC, x.id DESC
        LIMIT @recent_limit::int
      ) m
      LEFT JOIN run_agents ra ON ra.run_id = m.run_id
      LEFT JOIN agent_identities ai ON m.run_id IS NULL AND m.author_kind = 'agent' AND ai.agent_id = m.author_id
    ) w
    GROUP BY w.root_id, w.kind, w.id
  ) g
) p
WHERE p.position <= @row_limit::int
ORDER BY p.root_id, p.position;

-- name: GetChatMessageByClient :one
SELECT id, thread_id, COALESCE(refs #>> '{run_refusal,code}', '')::text AS run_refusal_code, COALESCE(refs #>> '{run_refusal,message}', '')::text AS run_refusal_message
FROM messages
WHERE conversation_id = @conversation_id AND author_kind = @author_kind AND author_id = @author_id AND client_id = @client_id::text;
