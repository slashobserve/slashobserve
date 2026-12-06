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
