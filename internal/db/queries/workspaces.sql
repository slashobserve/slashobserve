-- name: GetActiveWorkspace :one
SELECT id FROM workspaces WHERE id = @id AND state = 'active';
