-- name: InsertSavedAgent :one
INSERT INTO agents (name, owner_kind, owner_id, instructions, datasource_uids, folder_ids, tools, tell_user_ids, tell_team_ids,
  model, effort, cost_cap_usd, monthly_cap_usd, observation_id, builtin)
VALUES (@name, @owner_kind, @owner_id, @instructions, @datasource_uids::text[], @folder_ids::uuid[], @tools::text[],
  @tell_user_ids::uuid[], @tell_team_ids::uuid[], sqlc.narg('model')::text, sqlc.narg('effort')::text, @cost_cap_usd, @monthly_cap_usd,
  sqlc.narg('observation_id')::uuid, true)
RETURNING *;

-- name: GetSavedAgent :one
SELECT * FROM agents WHERE id = @id AND owner_id IS NOT NULL;

-- name: LockSavedAgent :one
SELECT * FROM agents WHERE id = @id AND owner_id IS NOT NULL FOR NO KEY UPDATE;

-- name: SavedAgentNameTaken :one
SELECT EXISTS (SELECT 1 FROM agents WHERE lower(name) = lower(@name::text) AND id IS DISTINCT FROM sqlc.narg('except_id')::uuid);

-- name: ListSavedAgents :many
SELECT a.* FROM agents a
LEFT JOIN observations o ON o.id = a.observation_id
WHERE a.owner_id IS NOT NULL
  AND (@sees_all::boolean
    OR (a.owner_kind = @owner_kind::text AND a.owner_id = @owner_id::uuid)
    OR o.folder_id = ANY(@folders::uuid[]))
  AND (sqlc.narg('state')::text IS NULL OR (CASE WHEN @module_off::boolean AND a.protocol <> 'a2a' AND a.state IN ('active', 'paused_budget', 'paused_admin') THEN 'paused_admin' ELSE a.state END) = sqlc.narg('state')::text)
  AND (sqlc.narg('cursor_updated_at')::timestamptz IS NULL
    OR (a.updated_at, a.id) < (sqlc.narg('cursor_updated_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY a.updated_at DESC, a.id DESC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountSavedAgents :one
SELECT count(*)::integer FROM agents a
LEFT JOIN observations o ON o.id = a.observation_id
WHERE a.owner_id IS NOT NULL
  AND (@sees_all::boolean
    OR (a.owner_kind = @owner_kind::text AND a.owner_id = @owner_id::uuid)
    OR o.folder_id = ANY(@folders::uuid[]))
  AND (sqlc.narg('state')::text IS NULL OR (CASE WHEN @module_off::boolean AND a.protocol <> 'a2a' AND a.state IN ('active', 'paused_budget', 'paused_admin') THEN 'paused_admin' ELSE a.state END) = sqlc.narg('state')::text);

-- name: UpdateSavedAgent :one
UPDATE agents
SET name = @name, instructions = @instructions, datasource_uids = @datasource_uids::text[], folder_ids = @folder_ids::uuid[],
    tools = @tools::text[], tell_user_ids = @tell_user_ids::uuid[], tell_team_ids = @tell_team_ids::uuid[],
    model = sqlc.narg('model')::text, effort = sqlc.narg('effort')::text, cost_cap_usd = @cost_cap_usd, monthly_cap_usd = @monthly_cap_usd,
    version = version + 1, updated_at = clock_timestamp()
WHERE id = @id AND owner_id IS NOT NULL
RETURNING *;

-- name: BumpSavedAgentVersion :one
UPDATE agents SET version = version + 1, updated_at = clock_timestamp() WHERE id = @id AND owner_id IS NOT NULL RETURNING *;

-- name: SetSavedAgentState :one
UPDATE agents SET state = @state, state_changed_at = clock_timestamp(), updated_at = clock_timestamp() WHERE id = @id AND owner_id IS NOT NULL RETURNING *;

-- name: SetSavedAgentObservation :one
UPDATE agents SET observation_id = @observation_id WHERE id = @id AND owner_id IS NOT NULL RETURNING *;

-- name: DeleteSavedAgent :execrows
DELETE FROM agents WHERE id = @id AND owner_id IS NOT NULL;

-- name: SavedAgentOwnerNames :many
SELECT 'user'::text AS kind, u.id, COALESCE(NULLIF(u.name, ''), u.email)::text AS name FROM users u WHERE u.id = ANY(@ids::uuid[])
UNION ALL
SELECT 'service_account'::text AS kind, s.id, s.name::text AS name FROM service_accounts s WHERE s.id = ANY(@ids::uuid[]);

-- name: SavedAgentTellUsers :many
SELECT u.id, COALESCE(NULLIF(u.name, ''), u.email)::text AS name FROM users u WHERE u.id = ANY(@ids::uuid[]) AND u.deactivated_at IS NULL;

-- name: SavedAgentTellTeams :many
SELECT t.id, t.name FROM teams t WHERE t.id = ANY(@ids::uuid[]);

-- name: ListSavedAgentsInStates :many
SELECT * FROM agents WHERE owner_id IS NOT NULL AND state = ANY(@states::text[]) ORDER BY id;

-- name: MoveSavedAgentsState :many
UPDATE agents SET state = @to_state, state_changed_at = clock_timestamp(), updated_at = clock_timestamp()
WHERE owner_id IS NOT NULL AND state = ANY(@from_states::text[])
RETURNING *;

-- name: SavedAgentSpendSince :many
SELECT a.id AS agent_id,
  coalesce(sum(CASE
    WHEN r.run_usage IS NOT NULL THEN
      CASE WHEN r.finished_at >= @since THEN coalesce((r.run_usage->>'cost_usd')::float8,
        CASE WHEN coalesce((r.run_usage->>'model_calls')::int, 0) > 0 THEN coalesce(((r.input #>> '{scope,agent,cost_cap_usd}'))::float8, a.cost_cap_usd) END, 0)
      ELSE 0 END
    WHEN r.status IN ('queued', 'running') THEN coalesce((s.state->'live'->>'cost_usd')::float8,
      CASE WHEN coalesce((s.state->'live'->>'model_calls')::int, 0) > 0 THEN coalesce(((r.input #>> '{scope,agent,cost_cap_usd}'))::float8, a.cost_cap_usd) END, 0)
    ELSE 0 END), 0)::float8 AS cost_usd,
  coalesce(sum(CASE
    WHEN r.run_usage IS NULL AND r.status IN ('queued', 'running')
      AND (s.state->'live'->>'cost_usd') IS NULL AND coalesce((s.state->'live'->>'model_calls')::int, 0) = 0
    THEN coalesce(((r.input #>> '{scope,agent,cost_cap_usd}'))::float8, a.cost_cap_usd)
    ELSE 0 END), 0)::float8 AS held_usd
FROM agents a
LEFT JOIN run_rows r ON r.agent_id = a.id AND NOT (r.input ? 'agent_id') AND r.created_at >= @created_since
LEFT JOIN LATERAL (SELECT q.session AS state FROM runs q
  WHERE q.id = r.id AND (q.session ->> 'attempt')::integer = q.attempt AND q.usage IS NULL AND q.state IN ('running', 'canceling')) s ON true
WHERE a.id = ANY(@agent_ids::uuid[])
GROUP BY a.id;

-- name: InsertA2AAgent :one
INSERT INTO agents (id, name, owner_kind, owner_id, datasource_uids, folder_ids, tell_user_ids, tell_team_ids,
  cost_cap_usd, monthly_cap_usd, observation_id, protocol, builtin, role, write_mode, allow_private,
  card_url, card, card_fetched_at, skills, binding, endpoint_url, auth_kind, secret)
VALUES (@id, @name, @owner_kind, @owner_id, @datasource_uids::text[], @folder_ids::uuid[], @tell_user_ids::uuid[], @tell_team_ids::uuid[],
  @cost_cap_usd, @monthly_cap_usd, sqlc.narg('observation_id')::uuid, 'a2a', false, @role, @write_mode, @allow_private,
  @card_url, @card, clock_timestamp(), @skills, @binding, @endpoint_url, sqlc.narg('auth_kind')::text, sqlc.narg('secret')::bytea)
RETURNING *;

-- name: UpdateA2AAgent :one
UPDATE agents
SET name = @name, datasource_uids = @datasource_uids::text[], folder_ids = @folder_ids::uuid[],
    tell_user_ids = @tell_user_ids::uuid[], tell_team_ids = @tell_team_ids::uuid[],
    role = @role, write_mode = @write_mode, allow_private = @allow_private,
    card_url = @card_url, card = @card, card_fetched_at = @card_fetched_at, skills = @skills, binding = @binding, endpoint_url = @endpoint_url,
    auth_kind = sqlc.narg('auth_kind')::text, secret = sqlc.narg('secret')::bytea,
    version = version + 1, updated_at = clock_timestamp()
WHERE id = @id AND protocol = 'a2a' AND owner_id IS NOT NULL
RETURNING *;

-- name: CountA2AAgents :one
SELECT count(*)::integer FROM agents WHERE protocol = 'a2a';

-- name: LockA2AAgents :exec
SELECT pg_advisory_xact_lock(hashtextextended('a2a_agents:' || current_setting('slashobserve.workspace_id'), 0));

-- name: ListSavedAgentVersions :many
SELECT e.id, e.occurred_at, e.actor_kind, e.actor_id, e.actor_name, e.data
FROM audit_events e
WHERE e.target_kind = 'saved_agent' AND e.target_id = @agent_id::text AND e.action = 'saved_agent.update' AND e.outcome = 'success'
ORDER BY (e.data->>'version')::int DESC NULLS LAST, e.occurred_at DESC, e.id DESC
LIMIT sqlc.narg('lim')::int OFFSET @row_offset::int;

-- name: CountSavedAgentVersions :one
SELECT count(*)::integer FROM audit_events e
WHERE e.target_kind = 'saved_agent' AND e.target_id = @agent_id::text AND e.action = 'saved_agent.update' AND e.outcome = 'success';

-- name: ListA2AAgents :many
SELECT * FROM agents WHERE protocol = 'a2a' ORDER BY id;

-- name: LockSavedAgentAgainstNewRuns :exec
SELECT id FROM agents WHERE id = @id AND owner_id IS NOT NULL FOR UPDATE;
