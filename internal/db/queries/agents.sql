-- name: AgentRunStats :one
SELECT count(*)::int AS runs,
       (count(*) FILTER (WHERE r.state = 'failed'))::int AS failed,
       coalesce(sum((r.run_usage->>'cost_usd')::float8), 0)::float8 AS cost_usd,
       (count(*) FILTER (WHERE r.state IN ('succeeded', 'failed') AND (r.run_usage->>'cost_usd') IS NULL))::int AS unpriced,
       (count(*) FILTER (WHERE r.state IN ('succeeded', 'failed') AND (r.run_usage->>'cost_usd') IS NOT NULL))::int AS priced,
       (count(*) FILTER (WHERE r.started_at IS NOT NULL))::int AS started,
       coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM r.started_at - r.created_at)) FILTER (WHERE r.started_at IS NOT NULL), 0)::float8 AS median_queue_wait_seconds
FROM run_rows r
WHERE r.assigned_kind = @assigned_kind::text AND r.run_origin <> 'system'
  AND r.assigned_id IS NOT DISTINCT FROM sqlc.narg('assigned_id')::uuid
  AND (sqlc.narg('requested_by')::uuid IS NULL OR (r.requested_by_kind = 'user' AND r.requested_by_id = sqlc.narg('requested_by')::uuid))
  AND r.run_origin <> 'system'
  AND (r.assigned_kind <> 'builtin' OR r.run_origin IN ('person', 'mention'))
  AND r.created_at >= now() - interval '7 days';

-- name: ConnectedGrantsOf :many
SELECT g.id, c.name AS client_name, g.mode, g.created_at,
       w.seen_at AS worker_seen_at,
       EXISTS (
         SELECT 1 FROM runs r JOIN agents ra ON ra.id = r.agent_id
         WHERE r.state IN ('running', 'canceling') AND ra.grant_id = g.id AND r.lease_until > clock_timestamp()
       ) AS worker_working,
       (SELECT count(*) FROM activity a
        WHERE a.actor_kind = 'user' AND a.actor_id = g.user_id
          AND a.origin = 'mcp' AND a.origin_client IS NOT DISTINCT FROM c.name
          AND a.created_at >= now() - interval '7 days')::int AS writes_7d,
       clock_timestamp()::timestamptz AS checked_at
FROM oauth_grants g
JOIN oauth_clients c ON c.id = g.client_id
LEFT JOIN agent_workers w ON w.id = 'grant:' || g.id::text
WHERE g.user_id = @user_id
  AND oauth_grant_live(g)
ORDER BY g.created_at DESC, g.id DESC
LIMIT sqlc.narg('lim')::int OFFSET @row_offset::int;

-- name: RunTakingServiceAccounts :many
SELECT s.id, s.name,
       w.seen_at AS worker_seen_at,
       EXISTS (
         SELECT 1 FROM runs r JOIN agents ra ON ra.id = r.agent_id
         WHERE r.state IN ('running', 'canceling') AND ra.service_account_id = s.id AND r.lease_until > clock_timestamp()
       ) AS worker_working,
       clock_timestamp()::timestamptz AS checked_at
FROM service_accounts s
LEFT JOIN agent_workers w ON w.id = 'service_account:' || s.id::text
WHERE s.takes_runs
ORDER BY s.name, s.id
LIMIT sqlc.narg('lim')::int OFFSET @row_offset::int;

-- name: CountRunTakingServiceAccounts :one
SELECT count(*) FROM service_accounts WHERE takes_runs;

-- name: ListAgentRuns :many
SELECT r.id, r.intent, r.investigation, r.title, r.prompt, r.state, r.result_kind, r.failure_code,
       r.base_version, r.comment_id, r.thread_message_id, r.dashboard_id, r.subject_observation_id,
       r.created_at, r.started_at, r.finished_at,
       ((r.run_usage->>'cost_usd') IS NOT NULL)::boolean AS priced,
       coalesce((r.run_usage->>'cost_usd')::float8, 0)::float8 AS cost_usd,
       r.requested_by_kind, r.requested_by_id, r.requested_by_name,
       r.observation_id, r.committed_kind, r.committed_version, r.committed_dashboard_id,
       d.id AS visible_dashboard_id, d.title AS dashboard_title,
       cd.id AS visible_committed_dashboard_id, cd.title AS committed_dashboard_title,
       o.id AS visible_observation_id, o.title AS observation_title
FROM run_rows r
LEFT JOIN dashboards d ON d.id = r.dashboard_id AND d.folder_id = ANY(@folders::uuid[])
LEFT JOIN dashboards cd ON cd.id = r.committed_dashboard_id AND cd.folder_id = ANY(@folders::uuid[])
LEFT JOIN observations o ON o.id = coalesce(r.observation_id, CASE WHEN r.chat_id IS NULL THEN r.subject_observation_id END) AND o.folder_id = ANY(@folders::uuid[])
WHERE r.assigned_kind = @assigned_kind::text AND r.run_origin <> 'system'
  AND (sqlc.narg('assigned_id')::uuid IS NULL OR r.assigned_id = sqlc.narg('assigned_id')::uuid)
  AND r.intent <> 'suggest'
  AND r.run_origin <> 'system'
  AND (r.assigned_kind <> 'builtin' OR r.run_origin IN ('person', 'mention'))
  AND (sqlc.narg('requested_by')::uuid IS NULL OR (r.requested_by_kind = 'user' AND r.requested_by_id = sqlc.narg('requested_by')::uuid))
  AND (sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (r.created_at, r.id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY r.created_at DESC, r.id DESC
LIMIT @row_limit;

-- name: ListWorkingRuns :many
SELECT r.id, r.intent, r.investigation, r.title, r.prompt, r.state, r.created_at, r.started_at,
       r.base_version, r.comment_id, r.thread_message_id, r.dashboard_id, r.observation_id, r.subject_observation_id,
       r.assigned_kind, r.assigned_id,
       r.requested_by_kind, r.requested_by_id, r.requested_by_name,
       d.id AS visible_dashboard_id, d.title AS dashboard_title,
       o.id AS visible_observation_id, o.title AS observation_title
FROM run_rows r
LEFT JOIN dashboards d ON d.id = r.dashboard_id AND d.folder_id = ANY(@folders::uuid[])
LEFT JOIN observations o ON o.id = coalesce(r.observation_id, CASE WHEN r.chat_id IS NULL THEN r.subject_observation_id END) AND o.folder_id = ANY(@folders::uuid[])
WHERE r.state IN ('queued', 'running', 'canceling')
  AND r.intent <> 'suggest' AND r.archived_at IS NULL
  AND r.run_origin <> 'system'
  AND (r.assigned_kind <> 'builtin' OR r.run_origin IN ('person', 'mention'))
  AND (
    (r.requested_by_kind = @caller_kind AND r.requested_by_id = @caller_id)
    OR (d.id IS NOT NULL AND d.created_by_kind = @caller_kind AND d.created_by_id = @caller_id
      AND NOT (r.intent = 'ask' AND r.chat_id IS NOT NULL AND r.observation_id IS NULL))
    OR (o.id IS NOT NULL AND o.created_by_kind = @caller_kind AND o.created_by_id = @caller_id)
  )
  AND ((r.requested_by_kind = @caller_kind AND r.requested_by_id = @caller_id) OR @caller_admin::boolean
    OR NOT run_answer_kept_with_admins(r.id, '{}'))
ORDER BY r.created_at DESC, r.id DESC
LIMIT @row_limit;

-- name: GrantOwnedBy :one
SELECT EXISTS (SELECT 1 FROM oauth_grants WHERE id = @id AND user_id = @user_id);

-- name: ServiceAccountExists :one
SELECT EXISTS (SELECT 1 FROM service_accounts WHERE id = @id);
