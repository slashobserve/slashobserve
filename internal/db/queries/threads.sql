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

-- The first message of a thread has the thread's id, so a thread id finds its thread as well.
-- name: GetThreadOfMessage :one
SELECT r.* FROM messages m
JOIN thread_roots r ON r.workspace_id = m.workspace_id AND r.id = message_thread_id(m.id, m.conversation_id, m.thread_id)
WHERE m.id = @id AND m.kind IN ('message', 'run') AND m.state = 'sent';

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

-- name: ShareRunInThread :execrows
UPDATE runs SET input = input || jsonb_build_object('thread_message_id', @thread_message_id::uuid)
WHERE id = @id AND NOT input ? 'thread_message_id';

-- name: LockSharedRunsInThread :many
SELECT r.id, r.conversation_id AS chat_id, (r.input ->> 'thread_message_id')::uuid AS thread_message_id, f.answer_id AS finding_id FROM runs r
JOIN conversations cv ON cv.id = r.conversation_id AND cv.visibility = 'private'
JOIN thread_messages m ON m.id = (r.input ->> 'thread_message_id')::uuid
LEFT JOIN run_answers f ON f.run_id = r.id AND f.agent_request_id IS NOT NULL
WHERE m.thread_id = @thread_id
  AND r.requested_by_kind = @requested_by_kind AND r.requested_by_id = @requested_by_id
ORDER BY r.id
FOR UPDATE OF r;

-- name: WithdrawRunShares :exec
UPDATE runs SET input = input - 'thread_message_id' WHERE id = ANY(@ids::uuid[]);

-- name: DeleteSharedMessages :many
DELETE FROM thread_messages
WHERE thread_id = @thread_id AND (id = ANY(@message_ids::uuid[]) OR run_id = ANY(@run_ids::uuid[]))
RETURNING id;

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

-- name: DeleteMentions :exec
DELETE FROM thread_mentions WHERE message_id = @message_id;

-- name: InsertMention :exec
INSERT INTO thread_mentions (message_id, user_id, agent, agent_grant_id, agent_service_account_id, name)
VALUES (@message_id::uuid, sqlc.narg('user_id')::uuid, sqlc.narg('agent')::text, sqlc.narg('agent_grant_id')::uuid, sqlc.narg('agent_service_account_id')::uuid, @name::text);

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

-- name: CountObservationMessages :many
SELECT t.observation_id, count(*)::int AS messages
FROM thread_roots t
CROSS JOIN LATERAL thread_message_ids(t.id) AS tm(id)
JOIN messages m ON m.id = tm.id AND m.kind IN ('message', 'run') AND m.state = 'sent'
WHERE t.observation_id = ANY(@observation_ids::uuid[]) AND t.finding_id IS NULL
GROUP BY t.observation_id;

-- name: DeleteMessage :exec
DELETE FROM thread_messages WHERE id = @id;

-- name: DeleteThread :exec
DELETE FROM threads WHERE id = @id;

-- name: RunsOfMessages :many
SELECT DISTINCT ON (r.input ->> 'thread_message_id') (r.input ->> 'thread_message_id')::uuid AS thread_message_id, r.id,
  (CASE r.state WHEN 'canceling' THEN 'running' WHEN 'canceled' THEN 'failed' ELSE r.state END)::text AS status,
  (CASE WHEN a.grant_id IS NOT NULL THEN 'grant' WHEN a.service_account_id IS NOT NULL THEN 'service_account' ELSE 'builtin' END)::text AS assigned_kind
FROM runs r
LEFT JOIN agents a ON a.id = r.agent_id
WHERE r.input ? 'thread_message_id' AND r.input ->> 'thread_message_id' = ANY(ARRAY(SELECT unnest(@message_ids::uuid[])::text))
ORDER BY r.input ->> 'thread_message_id', r.created_at DESC, r.id DESC;

-- name: MarkThreadRead :exec
INSERT INTO thread_reads (user_id, thread_id, read_at)
SELECT u.id, @thread_id::uuid, clock_timestamp() FROM users u WHERE u.id = @user_id::uuid
ON CONFLICT (user_id, thread_id) DO UPDATE SET read_at = EXCLUDED.read_at;

-- name: UnreadThreads :many
SELECT t.thread_id AS id
FROM thread_id_map t
WHERE t.thread_id = ANY(@thread_ids::uuid[])
  AND EXISTS (
    SELECT 1 FROM thread_message_ids(t.thread_id) AS tm(id)
    JOIN messages m ON m.id = tm.id AND m.kind IN ('message', 'run') AND m.state = 'sent'
    WHERE NOT (m.run_id IS NULL AND m.author_kind = @reader_kind::text AND m.author_id = @reader_id::uuid)
      AND m.created_at > greatest(
        coalesce((SELECT r.read_at FROM thread_reads r WHERE r.user_id = @reader_id::uuid AND r.thread_id = t.thread_id), '-infinity'::timestamptz),
        (SELECT u.threads_seen_since FROM users u WHERE u.id = @reader_id::uuid)
      )
  );

-- name: AgentGrantIsLive :one
SELECT EXISTS (SELECT 1 FROM oauth_grants WHERE id = @id AND oauth_grant_live(oauth_grants))::boolean AS live;

-- name: ListAnsweredRuns :many
SELECT agent_request_id::uuid FROM run_answers WHERE run_id = ANY(@run_ids::uuid[]) AND agent_request_id IS NOT NULL;

