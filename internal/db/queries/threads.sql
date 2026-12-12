-- name: CreateThread :one
INSERT INTO threads (id, created_at, updated_at, dashboard_id, dashboard_version, panel_id, annotation_id, observation_id, proposal_id, anchor, block_id)
VALUES (
  coalesce(sqlc.narg('id')::uuid, gen_random_uuid()), coalesce(sqlc.narg('created_at')::timestamptz, clock_timestamp()), coalesce(sqlc.narg('created_at')::timestamptz, clock_timestamp()),
  sqlc.narg('dashboard_id')::uuid, sqlc.narg('dashboard_version')::integer, sqlc.narg('panel_id')::text,
  sqlc.narg('annotation_id')::uuid, sqlc.narg('observation_id')::uuid, sqlc.narg('proposal_id')::uuid,
  sqlc.narg('anchor')::jsonb, sqlc.narg('block_id')::uuid
)
RETURNING *;

-- name: CreateMessage :one
WITH clock AS (SELECT coalesce(sqlc.narg('created_at')::timestamptz, clock_timestamp()) AS at)
INSERT INTO thread_messages (
  id, thread_id, body, author_kind, author_id, author_name, author_email, origin, origin_client, created_at, updated_at,
  reply_to_id, observation_block_id, client_id
)
SELECT
  coalesce(sqlc.narg('id')::uuid, gen_random_uuid()), @thread_id::uuid, @body::text, @author_kind::text, @author_id::uuid,
  @author_name::text, sqlc.narg('author_email')::text, sqlc.narg('origin')::text, sqlc.narg('origin_client')::text, clock.at, clock.at,
  sqlc.narg('reply_to_id')::uuid, sqlc.narg('observation_block_id')::uuid, sqlc.narg('client_id')::uuid
FROM clock
ON CONFLICT (workspace_id, author_kind, author_id, client_id) WHERE client_id IS NOT NULL DO NOTHING
RETURNING *;

-- name: SetMessageRunRefusal :exec
UPDATE thread_messages SET run_refusal_code = @code::text, run_refusal_message = @message::text WHERE id = @id;

-- name: GetThread :one
SELECT * FROM thread_roots WHERE id = @id;

-- name: LockThreadRootMessage :one
SELECT id FROM messages WHERE id = @id FOR NO KEY UPDATE;

-- name: SetThreadAgent :one
UPDATE threads SET agent_kind = sqlc.narg('agent_kind')::text, agent_id = sqlc.narg('agent_id')::uuid, agent_off = @agent_off
WHERE id = @id
RETURNING *;

-- name: GetThreadOfMessage :one
WITH asked AS (
  SELECT m.id, m.conversation_id, m.thread_id FROM messages m
  WHERE (m.id = @id OR m.legacy_thread_id = @id) AND m.kind IN ('message', 'run') AND m.state = 'sent'
), named AS (
  SELECT message_thread_id(a.id, a.conversation_id, a.thread_id) AS id FROM asked a
  UNION ALL
  SELECT c.page_thread_id FROM conversations c WHERE c.page_thread_id = @id
)
SELECT r.* FROM thread_roots r
WHERE r.id IN (SELECT n.id FROM named n)
LIMIT 1;

-- name: LockDashboardKeyShare :one
SELECT id FROM dashboards WHERE id = @id FOR KEY SHARE;

-- name: LockDashboardKeyShareSkipLocked :one
SELECT folder_id FROM dashboards WHERE id = @id FOR KEY SHARE SKIP LOCKED;

-- name: LockObservationKeyShare :one
SELECT id FROM observations WHERE id = @id FOR KEY SHARE;

-- name: LockObservationKeyShareSkipLocked :one
SELECT folder_id FROM observations WHERE id = @id FOR KEY SHARE SKIP LOCKED;

-- name: LockProposalKeyShare :one
SELECT id FROM proposals WHERE id = @id FOR KEY SHARE;

-- name: LockAnnotationKeyShare :one
SELECT id FROM annotations WHERE id = @id FOR KEY SHARE;

-- name: InsertRunReply :one
INSERT INTO thread_messages (id, created_at, updated_at, thread_id, body, author_kind, author_id, author_name, origin, origin_client, run_id, run_assigned_kind, run_failed)
SELECT @id::uuid, @created_at::timestamptz, @created_at::timestamptz, @thread_id::uuid, @body::text, @author_kind::text, @author_id::uuid, @author_name::text,
  sqlc.narg('origin')::text, sqlc.narg('origin_client')::text, @run_id::uuid, @run_assigned_kind::text, @run_failed::boolean
WHERE NOT EXISTS (SELECT 1 FROM thread_messages WHERE run_id = @run_id::uuid AND thread_id = @thread_id::uuid)
  AND EXISTS (SELECT 1 FROM runs WHERE id = @run_id::uuid)
  AND NOT EXISTS (SELECT 1 FROM thread_messages WHERE run_id = @run_id::uuid)
RETURNING *;

-- name: GetRunProposalTitle :one
SELECT title FROM proposals WHERE run_id = @run_id ORDER BY created_at DESC, id LIMIT 1;

-- name: LockObservationBlock :one
SELECT id FROM observation_blocks WHERE id = @id AND observation_id = @observation_id FOR KEY SHARE;

-- name: EditMessage :one
UPDATE thread_messages
SET body = @body::text, edited_at = clock_timestamp(), updated_at = clock_timestamp()
WHERE id = @id
RETURNING *;

-- name: SetThreadStatus :one
UPDATE threads
SET status = @status::text,
  resolved_at = CASE WHEN @status::text = 'resolved' THEN now() END,
  resolved_by_kind = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_by_kind')::text END,
  resolved_by_id = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_by_id')::uuid END,
  resolved_by_name = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_by_name')::text END,
  resolved_origin = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_origin')::text END,
  resolved_origin_client = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_origin_client')::text END,
  resolved_run_id = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_run_id')::uuid END,
  resolved_by_version = CASE WHEN @status::text = 'resolved' THEN sqlc.narg('resolved_by_version')::integer END,
  updated_at = clock_timestamp()
WHERE id = @id AND status <> @status::text
RETURNING *;

-- name: UserMentionNames :many
SELECT u.id, u.name, u.email, coalesce(m.role, '')::text AS role, u.groups FROM users u
LEFT JOIN workspace_members m ON m.user_id = u.id AND m.state = 'active' AND m.workspace_id = current_setting('slashobserve.workspace_id')::uuid
WHERE u.id = ANY(@ids::uuid[]);

-- name: MentionCandidates :many
SELECT u.id, u.name, u.email, m.role, u.groups, lower(coalesce(nullif(u.name, ''), u.email))::text AS sort_key FROM users u
JOIN workspace_members m ON m.user_id = u.id AND m.state = 'active' AND m.workspace_id = current_setting('slashobserve.workspace_id')::uuid
WHERE u.id <> @self::uuid
  AND (u.name ILIKE @pattern::text ESCAPE '\' OR u.email ILIKE @pattern::text ESCAPE '\')
  AND (lower(coalesce(nullif(u.name, ''), u.email)), u.id) > (@after_key::text, @after_id::uuid)
ORDER BY lower(coalesce(nullif(u.name, ''), u.email)), u.id
LIMIT @row_limit;

-- name: MentionableGrant :one
SELECT coalesce(c.name, '')::text AS name
FROM oauth_grants g
JOIN oauth_clients c ON c.id = g.client_id
WHERE g.id = @id AND g.user_id = @user_id AND oauth_grant_live(g);

-- name: MentionableServiceAccount :one
SELECT name FROM service_accounts WHERE id = @id AND takes_runs;

-- name: MentionableAgentRow :one
SELECT a.name, (a.builtin AND a.owner_id IS NULL)::boolean AS observer, a.grant_id, a.service_account_id, (a.protocol = 'a2a')::boolean AS a2a
FROM agents a WHERE a.id = @id;

-- name: LockMentionableAgentRow :one
SELECT a.name, (a.protocol = 'a2a')::boolean AS a2a
FROM agents a WHERE a.id = @id FOR KEY SHARE;

-- name: CountObservationMessages :many
SELECT c.observation_id, count(m.id)::int AS messages
FROM conversations c
JOIN messages m ON m.conversation_id = c.id AND m.kind IN ('message', 'run') AND m.state = 'sent'
WHERE c.observation_id = ANY(@observation_ids::uuid[]) AND c.visibility = 'shared'
GROUP BY c.observation_id;

-- name: DeleteMessage :exec
DELETE FROM thread_messages WHERE id = @id;

-- name: DeleteThread :exec
WITH mapped AS (DELETE FROM thread_id_map WHERE thread_id = @id)
DELETE FROM threads WHERE id = @id;

-- name: RunsOfMessages :many
SELECT DISTINCT ON (r.input ->> 'thread_message_id') (r.input ->> 'thread_message_id')::uuid AS thread_message_id, r.id,
  (CASE r.state WHEN 'canceling' THEN 'running' WHEN 'canceled' THEN 'failed' ELSE r.state END)::text AS status,
  (CASE WHEN a.grant_id IS NOT NULL THEN 'grant' WHEN a.service_account_id IS NOT NULL THEN 'service_account' WHEN a.protocol = 'a2a' THEN 'a2a' ELSE 'builtin' END)::text AS assigned_kind
FROM runs r
LEFT JOIN agents a ON a.id = r.agent_id
WHERE r.input ? 'thread_message_id' AND r.input ->> 'thread_message_id' = ANY(ARRAY(SELECT unnest(@message_ids::uuid[])::text))
ORDER BY r.input ->> 'thread_message_id', r.created_at DESC, r.id DESC;

-- name: AgentGrantIsLive :one
SELECT EXISTS (SELECT 1 FROM oauth_grants WHERE id = @id AND oauth_grant_live(oauth_grants))::boolean AS live;

-- name: ListAnsweredRuns :many
SELECT agent_request_id::uuid FROM run_answers WHERE run_id = ANY(@run_ids::uuid[]) AND agent_request_id IS NOT NULL;

-- name: ThreadsWithAWaitingRun :many
SELECT h.thread_id::uuid AS thread_id, t.agent_id AS agent_id
FROM thread_homes h
JOIN messages t ON t.workspace_id = h.workspace_id AND t.id = h.message_id
JOIN runs r ON r.conversation_id = t.conversation_id AND r.thread_id = t.id AND r.agent_id = t.agent_id
WHERE h.thread_id = ANY(@thread_ids::uuid[]) AND t.agent_id IS NOT NULL AND r.state = 'input_required';

-- name: RunThreadIsPageDiscussion :one
SELECT EXISTS (
  SELECT 1 FROM messages m
  JOIN conversations c ON c.workspace_id = m.workspace_id AND c.id = m.conversation_id
  WHERE m.id = @thread_id::uuid AND m.conversation_id = @conversation_id::uuid
    AND m.thread_id IS NULL AND NOT (m.refs ? 'anchor') AND c.observation_id IS NOT NULL
)::boolean;

-- name: GetConversationSubject :one
SELECT dashboard_id, observation_id FROM conversations WHERE id = @id;

-- name: GetMessageThread :one
SELECT conversation_id, thread_id FROM messages WHERE id = @id;
