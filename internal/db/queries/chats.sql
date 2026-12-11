-- name: InsertChatConversation :exec
INSERT INTO conversations (id, subject_kind, dashboard_id, observation_id, visibility, owner_kind, owner_id, title, responder_id, scope)
VALUES (@id, CASE WHEN sqlc.narg('dashboard_id')::uuid IS NOT NULL THEN 'dashboard' WHEN sqlc.narg('observation_id')::uuid IS NOT NULL THEN 'observation' ELSE 'home' END,
  sqlc.narg('dashboard_id')::uuid, sqlc.narg('observation_id')::uuid, 'private',
  CASE WHEN @owner_kind::text = 'user' THEN 'person' ELSE 'agent' END,
  CASE WHEN @owner_kind::text = 'user' THEN @owner_id::uuid ELSE (SELECT a.id FROM agents a WHERE a.service_account_id = @owner_id::uuid) END,
  sqlc.narg('title')::text,
  (SELECT a.id FROM agents a WHERE a.builtin AND a.owner_id IS NULL),
  sqlc.narg('scope')::jsonb)
ON CONFLICT DO NOTHING;

-- name: CreateChat :one
INSERT INTO chats (id, owner_kind, owner_id, title, dashboard_id, observation_id, scope)
VALUES (@id, @owner_kind::text, @owner_id::uuid, sqlc.narg('title')::text, sqlc.narg('dashboard_id')::uuid, sqlc.narg('observation_id')::uuid, sqlc.narg('scope')::jsonb)
RETURNING *;

-- name: GetChat :one
SELECT c.*, coalesce(owner.requested_by_name, '')::text AS owner_name, d.title AS dashboard_title
FROM chat_rows c
LEFT JOIN LATERAL (
  SELECT t.requested_by_name FROM runs t WHERE t.conversation_id = c.id ORDER BY t.created_at, t.id LIMIT 1
) owner ON true
LEFT JOIN dashboards d ON d.id = c.dashboard_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[])
WHERE c.id = @id
  AND (sqlc.narg('owner_id')::uuid IS NULL OR (c.owner_kind = sqlc.narg('owner_kind')::text AND c.owner_id = sqlc.narg('owner_id')::uuid));

-- name: TouchChat :one
WITH chat AS (
  UPDATE chats SET last_turn_at = clock_timestamp()
  WHERE chats.id = @id AND EXISTS (
    SELECT 1 FROM chat_rows x WHERE x.id = chats.id AND x.owner_kind = @owner_kind AND x.owner_id = @owner_id AND x.archived_at IS NULL)
  RETURNING chats.id
), conversation AS (
  UPDATE conversations SET last_message_at = clock_timestamp()
  WHERE conversations.id IN (SELECT id FROM chat)
)
SELECT x.* FROM chat_rows x JOIN chat ON chat.id = x.id;

-- name: TouchLatestDashboardChat :one
WITH latest AS (
  SELECT l.id FROM chat_rows l
  WHERE l.owner_kind = @owner_kind AND l.owner_id = @owner_id AND l.dashboard_id = @dashboard_id AND l.archived_at IS NULL
  ORDER BY l.last_turn_at DESC, l.id DESC
  LIMIT 1
), chat AS (
  UPDATE chats SET last_turn_at = clock_timestamp()
  WHERE chats.id = (SELECT id FROM latest)
  RETURNING chats.id
), conversation AS (
  UPDATE conversations SET last_message_at = clock_timestamp()
  WHERE conversations.id IN (SELECT id FROM chat)
)
SELECT x.* FROM chat_rows x JOIN chat ON chat.id = x.id;

-- name: LockConversation :one
SELECT id FROM conversations WHERE id = @id FOR NO KEY UPDATE;

-- name: ArchiveChat :one
WITH chat AS (
  SELECT x.* FROM chat_rows x WHERE x.id = @id AND x.owner_kind = @owner_kind AND x.owner_id = @owner_id
), unqueued_messages AS (
  DELETE FROM messages m
  USING chat c
  WHERE m.conversation_id = c.id AND m.state = 'queued'
), archived AS (
  UPDATE chats SET archived_at = coalesce(chats.archived_at, clock_timestamp())
  FROM chat c WHERE chats.id = c.id
  RETURNING chats.id
), archived_for_agent AS (
  UPDATE conversations v SET archived_at = coalesce(v.archived_at, clock_timestamp())
  FROM chat c JOIN archived a ON a.id = c.id
  WHERE v.id = c.id AND c.owner_kind = 'service_account'
), archived_for_owner AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, archived_at)
  SELECT c.owner_id, 'archive', 'conversation', c.id, clock_timestamp() FROM chat c JOIN archived a ON a.id = c.id
  WHERE c.owner_kind = 'user'
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
), turns AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, archived_at)
  SELECT r.requested_by_id, 'archive', 'run', r.id, clock_timestamp()
  FROM archived a JOIN runs r ON r.conversation_id = a.id
  WHERE r.requested_by_kind = 'user'
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
)
SELECT c.* FROM chat c JOIN archived a ON a.id = c.id;

-- name: SetChatSubjectDashboard :exec
WITH chat AS (
  UPDATE chats SET dashboard_id = @dashboard_id
  WHERE chats.id = @id AND chats.dashboard_id IS NULL AND chats.observation_id IS NULL
  RETURNING chats.id
)
UPDATE conversations SET subject_kind = 'dashboard', dashboard_id = @dashboard_id
FROM chat WHERE conversations.id = chat.id AND conversations.dashboard_id IS NULL AND conversations.observation_id IS NULL;

-- name: AttachRunChatToDashboard :exec
WITH chat AS (
  UPDATE chats SET dashboard_id = @dashboard_id
  FROM runs r
  WHERE r.id = @run_id AND chats.id = r.conversation_id
    AND chats.dashboard_id IS NULL AND chats.observation_id IS NULL
    AND EXISTS (SELECT 1 FROM chat_rows x WHERE x.id = chats.id AND x.owner_kind = @owner_kind AND x.owner_id = @owner_id)
  RETURNING chats.id
)
UPDATE conversations SET subject_kind = 'dashboard', dashboard_id = @dashboard_id
FROM chat WHERE conversations.id = chat.id AND conversations.dashboard_id IS NULL AND conversations.observation_id IS NULL;

-- name: ListChats :many
SELECT c.*, turns.count AS turns, coalesce(first.prompt, '')::text AS first_prompt, coalesce(first.requested_by_name, '')::text AS owner_name,
  last.id AS last_turn_id, coalesce(last.state, '')::text AS last_turn_state, coalesce(last.prompt, '')::text AS last_turn_prompt,
  coalesce(last.investigation, false)::boolean AS last_turn_investigation, last.subject_observation_id AS last_turn_subject_observation_id,
  last.anchor AS last_turn_anchor, last.block_id AS last_turn_block_id,
  d.title AS dashboard_title
FROM chat_rows c
LEFT JOIN dashboards d ON d.id = c.dashboard_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[])
CROSS JOIN LATERAL (SELECT count(*) AS count FROM runs t WHERE t.conversation_id = c.id) turns
LEFT JOIN LATERAL (
  SELECT t.prompt, t.requested_by_name FROM run_rows t WHERE t.conversation_id = c.id ORDER BY t.created_at, t.id LIMIT 1
) first ON true
LEFT JOIN LATERAL (
  SELECT t.id, t.state, t.prompt, t.investigation, t.subject_observation_id, t.anchor, (t.input ->> 'block_id')::uuid AS block_id
  FROM run_rows t WHERE t.conversation_id = c.id ORDER BY t.created_at DESC, t.id DESC LIMIT 1
) last ON true
WHERE (sqlc.narg('owner_id')::uuid IS NULL OR (c.owner_kind = sqlc.narg('owner_kind')::text AND c.owner_id = sqlc.narg('owner_id')::uuid))
  AND c.archived_at IS NULL
  AND (sqlc.narg('dashboard_id')::uuid IS NULL OR c.dashboard_id = sqlc.narg('dashboard_id')::uuid)
  AND (sqlc.narg('observation_id')::uuid IS NULL OR c.observation_id = sqlc.narg('observation_id')::uuid)
  AND (sqlc.narg('pinned')::boolean IS NULL OR (c.pinned_at IS NOT NULL) = sqlc.narg('pinned')::boolean)
  AND (sqlc.narg('pattern')::text IS NULL OR c.title ILIKE sqlc.narg('pattern')::text OR EXISTS (
    SELECT 1 FROM run_rows t WHERE t.conversation_id = c.id AND t.prompt ILIKE sqlc.narg('pattern')::text))
  AND (sqlc.narg('cursor_at')::timestamptz IS NULL
    OR ((@pinned_first::boolean AND c.pinned_at IS NOT NULL) = @cursor_pinned::boolean
      AND (c.last_turn_at, c.id) < (sqlc.narg('cursor_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
    OR (@cursor_pinned::boolean AND NOT (@pinned_first::boolean AND c.pinned_at IS NOT NULL)))
ORDER BY (@pinned_first::boolean AND c.pinned_at IS NOT NULL) DESC, c.last_turn_at DESC, c.id DESC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountChats :one
SELECT count(*) FROM chat_rows c
WHERE (sqlc.narg('owner_id')::uuid IS NULL OR (c.owner_kind = sqlc.narg('owner_kind')::text AND c.owner_id = sqlc.narg('owner_id')::uuid))
  AND c.archived_at IS NULL
  AND (sqlc.narg('dashboard_id')::uuid IS NULL OR c.dashboard_id = sqlc.narg('dashboard_id')::uuid)
  AND (sqlc.narg('observation_id')::uuid IS NULL OR c.observation_id = sqlc.narg('observation_id')::uuid)
  AND (sqlc.narg('pinned')::boolean IS NULL OR (c.pinned_at IS NOT NULL) = sqlc.narg('pinned')::boolean)
  AND (sqlc.narg('pattern')::text IS NULL OR c.title ILIKE sqlc.narg('pattern')::text OR EXISTS (
    SELECT 1 FROM run_rows t WHERE t.conversation_id = c.id AND t.prompt ILIKE sqlc.narg('pattern')::text));

-- name: ListChatRequests :many
SELECT * FROM run_rows WHERE conversation_id = @chat_id ORDER BY created_at, id;

-- name: DeleteChatsEmptiedByDashboardDelete :one
WITH emptied AS (
  DELETE FROM chats c
  WHERE c.dashboard_id = @dashboard_id
    AND NOT EXISTS (SELECT 1 FROM runs r WHERE r.conversation_id = c.id AND r.dashboard_id IS DISTINCT FROM @dashboard_id)
  RETURNING c.id
), private_emptied AS (
  SELECT v.id FROM conversations v JOIN emptied e ON e.id = v.id WHERE v.visibility = 'private'
), threads_cleared AS (
  UPDATE runs r SET thread_id = NULL FROM private_emptied g WHERE r.conversation_id = g.id AND r.thread_id IS NOT NULL
), conversations_gone AS (
  DELETE FROM conversations v USING private_emptied g WHERE v.id = g.id
)
SELECT count(*) AS deleted FROM emptied;

-- name: GetOwnChatScope :one
SELECT scope FROM chat_rows
WHERE id = @id AND owner_kind = @owner_kind AND owner_id = @owner_id AND archived_at IS NULL;

-- name: SetChatScope :one
WITH chat AS (
  UPDATE chats SET scope = sqlc.narg('scope')::jsonb
  WHERE chats.id = @id AND EXISTS (
    SELECT 1 FROM chat_rows x WHERE x.id = chats.id AND x.owner_kind = @owner_kind AND x.owner_id = @owner_id AND x.archived_at IS NULL)
  RETURNING chats.id
), conversation AS (
  UPDATE conversations SET scope = sqlc.narg('scope')::jsonb
  WHERE conversations.id IN (SELECT id FROM chat)
)
SELECT x.* FROM chat_rows x JOIN chat ON chat.id = x.id;
