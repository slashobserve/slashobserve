-- name: InsertChatTurnMessage :one
INSERT INTO messages (id, conversation_id, kind, state, author_kind, author_id, author_name, author_email, origin, origin_client, body, refs, client_id)
VALUES (@id, @conversation_id, 'message', 'sent', @author_kind::text, @author_id::uuid, @author_name::text, sqlc.narg('author_email')::text,
  sqlc.narg('origin')::text, sqlc.narg('origin_client')::text, @body::text, @refs::jsonb, sqlc.narg('client_id')::text)
ON CONFLICT ON CONSTRAINT messages_client_key DO UPDATE
SET state = 'sent', body = EXCLUDED.body, refs = EXCLUDED.refs, author_name = EXCLUDED.author_name, author_email = EXCLUDED.author_email,
  origin = EXCLUDED.origin, origin_client = EXCLUDED.origin_client, due_at = NULL, starting_until = NULL, created_at = clock_timestamp(),
  edited_at = NULL, start_attempts = 0, model = NULL, effort = NULL
WHERE messages.state = 'queued' AND messages.conversation_id = EXCLUDED.conversation_id
RETURNING id;

-- name: NewMessageStamp :one
SELECT gen_random_uuid()::uuid AS id, clock_timestamp()::timestamptz AS at;

-- name: GetSharedConversation :one
SELECT id FROM conversations
WHERE visibility = 'shared' AND subject_kind = @subject_kind::text
  AND COALESCE(dashboard_id, observation_id, proposal_id, agent_id) IS NOT DISTINCT FROM sqlc.narg('subject_id')::uuid
ORDER BY created_at, id
LIMIT 1;

-- name: InsertSharedConversation :one
INSERT INTO conversations (subject_kind, dashboard_id, observation_id, proposal_id, visibility)
VALUES (@subject_kind::text,
  CASE WHEN @subject_kind::text = 'dashboard' THEN sqlc.narg('subject_id')::uuid END,
  CASE WHEN @subject_kind::text = 'observation' THEN sqlc.narg('subject_id')::uuid END,
  CASE WHEN @subject_kind::text = 'proposal' THEN sqlc.narg('subject_id')::uuid END,
  'shared')
ON CONFLICT DO NOTHING
RETURNING id;

-- name: GetThreadHome :one
SELECT conversation_id, message_id FROM thread_homes WHERE thread_id = @thread_id;

-- name: SetConversationPageThread :one
UPDATE conversations SET page_thread_id = COALESCE(page_thread_id, @thread_id::uuid) WHERE id = @conversation_id::uuid RETURNING page_thread_id::uuid;

-- name: InsertThreadMessage :one
INSERT INTO messages (id, conversation_id, thread_id, reply_to_id, kind, state, author_kind, author_id, author_name, author_email, origin, origin_client,
  body, refs, dashboard_id, dashboard_version, client_id, created_at)
VALUES (@id::uuid, @conversation_id::uuid, sqlc.narg('thread_id')::uuid, sqlc.narg('reply_to_id')::uuid, 'message', 'sent', @author_kind::text, @author_id::uuid,
  @author_name::text, sqlc.narg('author_email')::text, sqlc.narg('origin')::text, sqlc.narg('origin_client')::text, @body::text, @refs::jsonb,
  sqlc.narg('dashboard_id')::uuid, sqlc.narg('dashboard_version')::integer, sqlc.narg('client_id')::text, @created_at::timestamptz)
ON CONFLICT ON CONSTRAINT messages_client_key DO NOTHING
RETURNING created_at;

-- name: InsertRunReplyMessage :one
INSERT INTO messages (id, conversation_id, thread_id, kind, state, run_id, author_kind, author_id, author_name, origin, origin_client, body, created_at)
SELECT @id::uuid, @conversation_id::uuid, sqlc.narg('thread_id')::uuid, 'run', 'sent', @run_id::uuid, @author_kind::text, @author_id::uuid, @author_name::text,
  sqlc.narg('origin')::text, sqlc.narg('origin_client')::text, @body::text, clock_timestamp()
WHERE NOT EXISTS (
    SELECT 1 FROM messages WHERE run_id = @run_id::uuid AND kind = 'run'
      AND conversation_id = @conversation_id::uuid AND thread_id IS NOT DISTINCT FROM sqlc.narg('thread_id')::uuid
  )
  AND EXISTS (SELECT 1 FROM runs WHERE id = @run_id::uuid)
RETURNING created_at;

-- name: TouchThread :exec
WITH touched AS (
  UPDATE conversations SET last_message_at = @at::timestamptz WHERE id = @conversation_id::uuid
)
UPDATE messages SET last_reply_at = @at::timestamptz WHERE id = sqlc.narg('root_id')::uuid;

-- name: EditMessageBody :exec
UPDATE messages SET body = @body::text, edited_at = clock_timestamp() WHERE id = @id;

-- name: SetMessageRefusalRef :exec
UPDATE messages SET refs = refs || jsonb_build_object('run_refusal', jsonb_build_object('code', @code::text, 'message', @message::text)) WHERE id = @id;

-- name: SetMessageMentions :exec
UPDATE messages m SET refs = (m.refs - 'mentions') || COALESCE((SELECT jsonb_build_object('mentions', jsonb_agg(
    CASE WHEN x.user_id IS NOT NULL THEN jsonb_build_object('kind', 'user', 'id', x.user_id, 'name', x.name)
    ELSE jsonb_strip_nulls(jsonb_build_object('kind', 'agent', 'name', x.name, 'id', (SELECT a.id FROM agents a WHERE a.workspace_id = m.workspace_id AND (
        (x.agent IS NOT NULL AND a.builtin AND a.owner_id IS NULL) OR a.grant_id = x.grant_id OR a.service_account_id = x.service_account_id OR a.id = x.a2a_agent_id OR a.id = x.saved_agent_id))))
    END ORDER BY x.name, x.user_id))
  FROM jsonb_to_recordset(@mentions::jsonb) AS x(user_id uuid, agent text, grant_id uuid, service_account_id uuid, a2a_agent_id uuid, saved_agent_id uuid, name text) HAVING count(*) > 0), '{}'::jsonb)
WHERE m.id = @id;

-- name: GetDigestRoot :one
SELECT body, refs FROM messages WHERE id = @id;

-- name: SetMessageDigest :exec
UPDATE messages SET digest = CASE WHEN resolved_at IS NULL THEN @digest::jsonb ELSE @digest::jsonb || '{"resolved": true}'::jsonb END
WHERE id = @id;

-- name: DeleteThreadMessages :exec
WITH unpaged AS (UPDATE conversations SET page_thread_id = NULL WHERE page_thread_id = @thread_id::uuid)
DELETE FROM messages WHERE id IN (SELECT thread_message_ids(@thread_id::uuid));

-- name: DeleteMessagesByID :exec
DELETE FROM messages WHERE id = ANY(@ids::uuid[]);

-- name: ReadThreadMessages :many
SELECT m.id,
  message_thread_id(m.id, m.conversation_id, m.thread_id)::uuid AS thread_id,
  m.body, m.author_kind, m.author_id, m.author_name, m.author_email, m.origin, m.origin_client,
  m.created_at, COALESCE(m.edited_at, m.created_at)::timestamptz AS updated_at, m.edited_at,
  m.run_id,
  m.reply_to_id,
  (m.refs #>> '{anchor,block_id}')::uuid AS observation_block_id,
  m.client_id::uuid AS client_id,
  COALESCE(m.refs #>> '{run_refusal,code}', '')::text AS run_refusal_code,
  COALESCE(m.refs #>> '{run_refusal,message}', '')::text AS run_refusal_message,
  (m.id = message_thread_id(m.id, m.conversation_id, m.thread_id) OR COALESCE(m.legacy_thread_id = message_thread_id(m.id, m.conversation_id, m.thread_id), false))::boolean AS is_root
FROM messages m
WHERE m.id = ANY(@ids::uuid[]) AND m.kind IN ('message', 'run') AND m.state = 'sent' AND message_thread_id(m.id, m.conversation_id, m.thread_id) IS NOT NULL;

-- name: ThreadMessageIDByClient :one
SELECT id FROM messages WHERE author_kind = @author_kind AND author_id = @author_id AND client_id = @client_id::text AND message_thread_id(messages.id, messages.conversation_id, messages.thread_id) IS NOT NULL;

-- name: ListThreadMessageIDs :many
SELECT sqlc.embed(t), m.id AS message_id, m.created_at AS message_created_at
FROM thread_roots t
CROSS JOIN LATERAL thread_message_ids(t.id) AS tm(id)
JOIN messages m ON m.id = tm.id AND m.kind IN ('message', 'run') AND m.state = 'sent'
WHERE (t.dashboard_id = sqlc.narg('dashboard_id')::uuid
    OR t.annotation_id = sqlc.narg('annotation_id')::uuid
    OR t.observation_id = sqlc.narg('observation_id')::uuid
    OR t.proposal_id = sqlc.narg('proposal_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR t.status = sqlc.narg('status')::text)
  AND (sqlc.narg('panel_id')::text IS NULL OR t.panel_id = sqlc.narg('panel_id')::text)
  AND (sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (m.created_at, m.id) > (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY m.created_at, m.id
LIMIT @row_limit;

-- name: LockMessageInThread :one
SELECT id FROM messages WHERE id = @id AND message_thread_id(messages.id, messages.conversation_id, messages.thread_id) = @thread_id FOR KEY SHARE;

-- name: ListReplyQuotes :many
SELECT m.id AS message_id, q.id AS quoted_id, q.author_kind, q.author_id, q.author_name, q.origin, q.origin_client,
  q.run_id,
  left(q.body, 200)::text AS excerpt
FROM messages m
JOIN messages q ON q.id = m.reply_to_id
WHERE m.id = ANY(@message_ids::uuid[]);

-- name: ListMentions :many
SELECT m.id AS message_id,
  (CASE WHEN e.mention ->> 'kind' = 'user' THEN (e.mention ->> 'id')::uuid END)::uuid AS user_id,
  (CASE WHEN e.mention ->> 'kind' = 'agent' AND a.builtin AND a.owner_id IS NULL THEN 'observe' ELSE '' END)::text AS agent,
  (e.mention ->> 'name')::text AS name,
  a.grant_id AS agent_grant_id,
  a.service_account_id AS agent_service_account_id,
  (CASE WHEN a.protocol = 'a2a' THEN a.id END)::uuid AS a2a_agent_id,
  (CASE WHEN a.owner_id IS NOT NULL AND a.grant_id IS NULL AND a.service_account_id IS NULL AND a.protocol <> 'a2a' THEN a.id END)::uuid AS saved_agent_id
FROM messages m
CROSS JOIN LATERAL jsonb_array_elements(COALESCE(m.refs -> 'mentions', '[]'::jsonb)) AS e(mention)
LEFT JOIN agents a ON e.mention ->> 'kind' = 'agent' AND a.id = (e.mention ->> 'id')::uuid
WHERE m.id = ANY(@message_ids::uuid[])
  AND (e.mention ->> 'kind' = 'user' OR (a.builtin AND a.owner_id IS NULL) OR a.grant_id IS NOT NULL OR a.service_account_id IS NOT NULL OR a.protocol = 'a2a' OR a.owner_id IS NOT NULL)
ORDER BY m.id, e.mention ->> 'kind', e.mention ->> 'name', e.mention ->> 'id';

-- name: ThreadsWithOtherAuthors :many
SELECT DISTINCT t.id::uuid AS thread_id FROM unnest(@thread_ids::uuid[]) AS t(id)
CROSS JOIN LATERAL thread_message_ids(t.id) AS tm(id)
JOIN messages m ON m.id = tm.id
WHERE m.kind IN ('message', 'run') AND m.state = 'sent'
  AND NOT (m.author_kind = @author_kind::text AND m.author_id = @author_id::uuid);


-- name: SetThreadConversationResponder :exec
UPDATE conversations SET responder_id = sqlc.narg('responder_id')::uuid, responder_ref = sqlc.narg('responder_ref')::jsonb
WHERE page_thread_id = @thread_id::uuid;

-- name: SetThreadRootStatus :one
UPDATE messages m
SET resolved_at = CASE WHEN @status::text = 'resolved' THEN now() END,
  resolved_by_kind = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_by_kind')::text END,
  resolved_by_id = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_by_id')::uuid END,
  resolved_by_name = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_by_name')::text END,
  resolved_run_id = NULL,
  resolved_by_version = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_by_version')::integer END,
  refs = CASE WHEN @status::text = 'resolved' AND (sqlc.narg('resolved_origin')::text IS NOT NULL OR sqlc.narg('resolved_origin_client')::text IS NOT NULL)
    THEN m.refs || jsonb_build_object('resolution', jsonb_strip_nulls(jsonb_build_object('origin', sqlc.narg('resolved_origin')::text, 'client', sqlc.narg('resolved_origin_client')::text)))
    ELSE m.refs - 'resolution' END,
  digest = CASE WHEN m.digest IS NULL THEN NULL WHEN @status::text = 'resolved' THEN m.digest || '{"resolved": true}'::jsonb ELSE m.digest - 'resolved' END
FROM thread_homes h
WHERE h.thread_id = @id::uuid AND m.workspace_id = h.workspace_id AND m.id = h.message_id
  AND (m.resolved_at IS NOT NULL) <> (@status::text = 'resolved')
RETURNING m.id;

-- name: SetThreadRootAgent :exec
UPDATE messages m
SET agent_id = COALESCE(
    (SELECT a.id FROM agents a WHERE a.workspace_id = m.workspace_id AND (
      (sqlc.narg('agent_kind')::text = 'builtin' AND a.builtin AND a.owner_id IS NULL)
      OR (sqlc.narg('agent_kind')::text = 'grant' AND a.grant_id = sqlc.narg('agent_id')::uuid)
      OR (sqlc.narg('agent_kind')::text = 'service_account' AND a.service_account_id = sqlc.narg('agent_id')::uuid)
      OR (sqlc.narg('agent_kind')::text = 'a2a' AND a.id = sqlc.narg('agent_id')::uuid)
      OR (sqlc.narg('agent_kind')::text = 'saved' AND a.id = sqlc.narg('agent_id')::uuid AND a.owner_id IS NOT NULL AND a.grant_id IS NULL AND a.service_account_id IS NULL AND a.protocol <> 'a2a'))),
    (SELECT a.id FROM agents a WHERE a.workspace_id = m.workspace_id AND a.id = m.agent_id AND sqlc.narg('agent_kind')::text IN ('grant', 'service_account')
      AND NOT a.builtin AND a.owner_id IS NULL AND a.grant_id IS NULL AND a.service_account_id IS NULL)),
  agent_off = @agent_off::boolean,
  refs = (m.refs - 'agent')
    || CASE WHEN sqlc.narg('agent_kind')::text = 'a2a' THEN jsonb_build_object('agent', jsonb_build_object('kind', 'a2a', 'id', sqlc.narg('agent_id')::uuid)) ELSE '{}'::jsonb END
FROM thread_homes h
WHERE h.thread_id = @id::uuid AND m.workspace_id = h.workspace_id AND m.id = h.message_id;
