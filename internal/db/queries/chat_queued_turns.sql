-- name: GetOwnChatForQueue :one
SELECT c.id, c.dashboard_id, c.observation_id,
  EXISTS (SELECT 1 FROM agent_requests r WHERE r.chat_id = c.id AND r.status IN ('queued', 'running')) AS active
FROM chats c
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
  AND NOT EXISTS (SELECT 1 FROM agent_requests r WHERE r.chat_id = q.chat_id AND r.status IN ('queued', 'running'));

-- name: ClaimChatQueuedTurn :one
UPDATE chat_queued_turns q
SET due_at = coalesce(q.due_at, clock_timestamp()),
  starting_until = clock_timestamp() + make_interval(secs => @lease_seconds::float8),
  start_attempts = q.start_attempts + 1
WHERE q.chat_id = @chat_id
  AND (q.due_at IS NOT NULL OR NOT EXISTS (SELECT 1 FROM agent_requests r WHERE r.chat_id = q.chat_id AND r.status IN ('queued', 'running')))
  AND (q.starting_until IS NULL OR q.starting_until < clock_timestamp())
RETURNING q.*;

-- name: ClaimDueChatQueuedTurns :many
WITH due AS (
  SELECT d.chat_id FROM chat_queued_turns d
  WHERE (d.due_at IS NOT NULL OR NOT EXISTS (SELECT 1 FROM agent_requests r WHERE r.chat_id = d.chat_id AND r.status IN ('queued', 'running')))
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
SELECT id, owner_kind, owner_id, dashboard_id, observation_id, archived_at FROM chats WHERE id = @id;

-- name: InsertRefusedChatTurn :one
INSERT INTO agent_requests (
  chat_id, intent, kind, investigation, dashboard_id, subject_observation_id, prompt,
  requested_by_kind, requested_by_id, requested_by_name, origin, client_id,
  state, status, failure_code, error, finished_at
) VALUES (
  @chat_id, @intent, @kind, @investigation, sqlc.narg('dashboard_id')::uuid, sqlc.narg('subject_observation_id')::uuid, @prompt,
  @requested_by_kind, @requested_by_id, @requested_by_name, sqlc.narg('origin')::text, @client_id,
  'failed', 'failed', @failure_code, @error, clock_timestamp()
)
ON CONFLICT (workspace_id, requested_by_kind, requested_by_id, client_id) WHERE client_id IS NOT NULL DO NOTHING
RETURNING *;

-- name: TouchQueuedChat :exec
UPDATE chats SET last_turn_at = clock_timestamp() WHERE id = @id;
