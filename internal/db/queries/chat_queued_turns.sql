-- name: GetOwnChatForQueue :one
SELECT c.id, c.dashboard_id, c.observation_id,
  EXISTS (SELECT 1 FROM runs r WHERE r.conversation_id = c.id AND r.state IN ('queued', 'running', 'canceling')) AS active
FROM chat_rows c
WHERE c.id = @id AND c.owner_kind = @owner_kind AND c.owner_id = @owner_id AND c.archived_at IS NULL;

-- name: UpsertChatQueuedTurn :one
INSERT INTO chat_queued_turns (chat_id, prompt, kind, requested_by_name, origin, model, effort, context)
VALUES (@chat_id, @prompt, @kind, @requested_by_name, sqlc.narg('origin')::text, sqlc.narg('model')::text, sqlc.narg('effort')::text, sqlc.narg('context')::jsonb)
ON CONFLICT (chat_id) DO UPDATE
SET prompt = EXCLUDED.prompt, kind = EXCLUDED.kind, requested_by_name = EXCLUDED.requested_by_name, origin = EXCLUDED.origin, model = EXCLUDED.model, effort = EXCLUDED.effort, context = EXCLUDED.context, updated_at = clock_timestamp()
WHERE chat_queued_turns.due_at IS NULL AND chat_queued_turns.starting_until IS NULL
RETURNING *;

-- name: RemoveChatQueuedTurn :one
DELETE FROM chat_queued_turns
WHERE chat_id = @chat_id AND due_at IS NULL AND starting_until IS NULL
RETURNING chat_id;

-- name: GetChatQueuedTurn :one
SELECT * FROM chat_queued_turns WHERE chat_id = @chat_id;

-- name: ListChatQueuedTurns :many
SELECT * FROM chat_queued_turns WHERE chat_id = ANY(@chat_ids::uuid[]);

-- name: MarkChatQueuedTurnDue :execrows
UPDATE chat_queued_turns q SET due_at = clock_timestamp()
WHERE q.chat_id = @chat_id AND q.due_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM runs r WHERE r.conversation_id = q.chat_id AND r.state IN ('queued', 'running', 'canceling'));

-- name: ClaimChatQueuedTurn :one
UPDATE chat_queued_turns q
SET due_at = coalesce(q.due_at, clock_timestamp()),
  starting_until = clock_timestamp() + make_interval(secs => @lease_seconds::float8),
  start_attempts = q.start_attempts + 1
WHERE q.chat_id = @chat_id
  AND (q.due_at IS NOT NULL OR NOT EXISTS (SELECT 1 FROM runs r WHERE r.conversation_id = q.chat_id AND r.state IN ('queued', 'running', 'canceling')))
  AND (q.starting_until IS NULL OR q.starting_until < clock_timestamp())
RETURNING q.*;

-- name: ClaimDueChatQueuedTurns :many
WITH due AS (
  SELECT d.chat_id FROM chat_queued_turns d
  WHERE (d.due_at IS NOT NULL OR NOT EXISTS (SELECT 1 FROM runs r WHERE r.conversation_id = d.chat_id AND r.state IN ('queued', 'running', 'canceling')))
    AND (d.starting_until IS NULL OR d.starting_until < clock_timestamp())
  ORDER BY d.created_at, d.chat_id
  LIMIT @row_limit
  FOR UPDATE OF d SKIP LOCKED
)
UPDATE chat_queued_turns q
SET due_at = coalesce(q.due_at, clock_timestamp()),
  starting_until = clock_timestamp() + make_interval(secs => @lease_seconds::float8),
  start_attempts = q.start_attempts + 1
FROM due
WHERE q.chat_id = due.chat_id
RETURNING q.*;

-- name: DeleteStartedChatQueuedTurn :execrows
DELETE FROM chat_queued_turns WHERE chat_id = @chat_id AND client_id = @client_id;

-- name: DeleteChatQueuedTurn :exec
DELETE FROM chat_queued_turns WHERE chat_id = @chat_id;

-- name: GetChatOfQueuedTurn :one
SELECT id, owner_kind, owner_id, dashboard_id, observation_id, archived_at FROM chat_rows WHERE id = @id;

-- name: InsertRefusedChatTurn :one
WITH turn AS (
  INSERT INTO messages (conversation_id, kind, state, author_kind, author_id, author_name, origin, body, client_id)
  VALUES (@chat_id, 'message', 'sent', @requested_by_kind::text, @requested_by_id::uuid, @requested_by_name::text, sqlc.narg('origin')::text, @prompt::text, @client_id::text)
  ON CONFLICT ON CONSTRAINT messages_client_key DO UPDATE SET state = 'sent', body = EXCLUDED.body, origin = EXCLUDED.origin, created_at = clock_timestamp()
  WHERE messages.state = 'queued'
  RETURNING id
)
INSERT INTO runs (
  id, conversation_id, message_id, kind, intent, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin,
  dashboard_id, input, state, failure_code, error, finished_at
)
SELECT turn.id, @chat_id, turn.id, @kind::text, @intent::text, (SELECT a.id FROM agents a WHERE a.builtin AND a.owner_id IS NULL),
  @requested_by_kind::text, @requested_by_id::uuid, @requested_by_name::text, 'person',
  sqlc.narg('dashboard_id')::uuid, @input::jsonb, 'failed', @failure_code::text, @error::text, clock_timestamp()
FROM turn
RETURNING id;

-- name: TouchQueuedChat :exec
UPDATE chats SET last_turn_at = clock_timestamp() WHERE id = @id;
