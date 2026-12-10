-- name: GetActiveWorkspace :one
SELECT id FROM workspaces WHERE id = @id AND state = 'active';

-- name: GetOwnWorkspace :one
SELECT slug, name FROM workspaces WHERE id = current_setting('slashobserve.workspace_id')::uuid;

-- name: RenameOwnWorkspace :execrows
UPDATE workspaces SET name = @name, updated_at = now() WHERE id = current_setting('slashobserve.workspace_id')::uuid;

-- name: GetWorkspaceSlug :one
SELECT slug FROM workspaces WHERE id = @id AND state = 'active';

-- name: ListLiveWorkspaces :many
SELECT id, slug, state FROM workspaces WHERE state <> 'deleting' ORDER BY created_at, id;

-- name: ListWorkspaces :many
SELECT id, slug, state FROM workspaces ORDER BY created_at, id;

-- name: CreateWorkspace :one
INSERT INTO workspaces (id, slug, name) VALUES (gen_random_uuid(), @slug, @name) RETURNING id;

-- name: CreateGeneralFolder :exec
INSERT INTO folders (workspace_id, title, general) VALUES (@workspace_id, 'General', true);

-- name: CreateObserverAgent :exec
INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, builtin) VALUES (@workspace_id, 'Observer', 'user', 1, true);

-- name: CopyFirstWorkspaceSettings :exec
INSERT INTO workspace_settings (workspace_id, key, value, source)
SELECT @workspace_id, key, value, source FROM workspace_settings
WHERE workspace_id = '00000000-0000-0000-0000-000000000001'::uuid AND NOT (key = ANY(@reserved_keys::text[]));

-- name: LockWorkspace :one
SELECT id, slug, name, state FROM workspaces WHERE id = @id FOR UPDATE;

-- name: LockOwnWorkspaceState :one
SELECT state FROM workspaces WHERE id = current_setting('slashobserve.workspace_id')::uuid FOR SHARE;

-- name: SetWorkspaceState :exec
UPDATE workspaces SET state = @state, state_changed_at = now(), updated_at = now() WHERE id = @id;

-- name: ListWorkspacesToPurge :many
SELECT id, slug FROM workspaces WHERE state = 'deleting' AND state_changed_at < now() - @settle::interval ORDER BY state_changed_at, id;

-- name: DeletePurgedWorkspace :execrows
DELETE FROM workspaces WHERE id = @id AND state = 'deleting';

-- name: AnnounceWorkspaces :exec
SELECT pg_notify('workspaces_changed', '');

-- name: ListWorkspacesForAdmin :many
SELECT w.id, w.slug, w.name, w.state, w.created_at, w.state_changed_at,
  (SELECT count(*) FROM workspace_members m WHERE m.workspace_id = w.id AND m.state = 'active')::integer AS member_count
FROM workspaces w ORDER BY w.created_at, w.id
LIMIT sqlc.narg('lim')::int OFFSET @row_offset::int;

-- name: CountWorkspaces :one
SELECT count(*) FROM workspaces;

-- name: GetWorkspaceForAdmin :one
SELECT w.id, w.slug, w.name, w.state, w.created_at, w.state_changed_at,
  (SELECT count(*) FROM workspace_members m WHERE m.workspace_id = w.id AND m.state = 'active')::integer AS member_count
FROM workspaces w WHERE w.id = @id;

-- name: RenameWorkspace :exec
UPDATE workspaces SET name = @name, updated_at = now() WHERE id = @id;
