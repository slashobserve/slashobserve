-- name: InsertSavedAgent :one
INSERT INTO agents (name, owner_kind, owner_id, instructions, datasource_uids, folder_ids, tools, tell_user_ids, tell_team_ids,
  model, effort, cost_cap_usd, observation_id)
VALUES (@name, @owner_kind, @owner_id, @instructions, @datasource_uids::text[], @folder_ids::uuid[], @tools::text[],
  @tell_user_ids::uuid[], @tell_team_ids::uuid[], sqlc.narg('model')::text, sqlc.narg('effort')::text, @cost_cap_usd,
  sqlc.narg('observation_id')::uuid)
RETURNING *;

-- name: GetSavedAgent :one
SELECT * FROM agents WHERE id = @id;

-- name: LockSavedAgent :one
SELECT * FROM agents WHERE id = @id FOR UPDATE;

-- name: SavedAgentNameTaken :one
SELECT EXISTS (SELECT 1 FROM agents WHERE lower(name) = lower(@name::text) AND id IS DISTINCT FROM sqlc.narg('except_id')::uuid);

-- name: ListSavedAgents :many
SELECT a.* FROM agents a
LEFT JOIN observations o ON o.id = a.observation_id
WHERE (@sees_all::boolean
    OR (a.owner_kind = @owner_kind::text AND a.owner_id = @owner_id::uuid)
    OR o.folder_id = ANY(@folders::uuid[]))
  AND (sqlc.narg('state')::text IS NULL OR a.state = sqlc.narg('state')::text)
  AND (sqlc.narg('cursor_updated_at')::timestamptz IS NULL
    OR (a.updated_at, a.id) < (sqlc.narg('cursor_updated_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY a.updated_at DESC, a.id DESC
LIMIT @row_limit;

-- name: UpdateSavedAgent :one
UPDATE agents
SET name = @name, instructions = @instructions, datasource_uids = @datasource_uids::text[], folder_ids = @folder_ids::uuid[],
    tools = @tools::text[], tell_user_ids = @tell_user_ids::uuid[], tell_team_ids = @tell_team_ids::uuid[],
    model = sqlc.narg('model')::text, effort = sqlc.narg('effort')::text, cost_cap_usd = @cost_cap_usd,
    updated_at = clock_timestamp()
WHERE id = @id
RETURNING *;

-- name: SetSavedAgentState :one
UPDATE agents SET state = @state, updated_at = clock_timestamp() WHERE id = @id RETURNING *;

-- name: SetSavedAgentObservation :one
UPDATE agents SET observation_id = @observation_id WHERE id = @id RETURNING *;

-- name: DeleteSavedAgent :execrows
DELETE FROM agents WHERE id = @id;

-- name: SavedAgentOwnerNames :many
SELECT 'user'::text AS kind, u.id, COALESCE(NULLIF(u.name, ''), u.email)::text AS name FROM users u WHERE u.id = ANY(@ids::uuid[])
UNION ALL
SELECT 'service_account'::text AS kind, s.id, s.name::text AS name FROM service_accounts s WHERE s.id = ANY(@ids::uuid[]);

-- name: SavedAgentTellUsers :many
SELECT u.id, COALESCE(NULLIF(u.name, ''), u.email)::text AS name FROM users u WHERE u.id = ANY(@ids::uuid[]) AND u.deactivated_at IS NULL;

-- name: SavedAgentTellTeams :many
SELECT t.id, t.name FROM teams t WHERE t.id = ANY(@ids::uuid[]);
