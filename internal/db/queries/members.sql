-- name: ListWorkspaceMembers :many
SELECT u.id, u.email, u.name, u.deactivated_at, u.install_admin_source, m.role, m.role_source, m.role_group, m.created_at
FROM workspace_members m JOIN users u ON u.id = m.user_id AND m.state = 'active'
WHERE m.workspace_id = current_setting('slashobserve.workspace_id')::uuid
  AND (sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (m.created_at, u.id) > (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY m.created_at, u.id
LIMIT @row_limit OFFSET @row_offset;

-- name: CountWorkspaceMembers :one
SELECT count(*)::integer FROM workspace_members m JOIN users u ON u.id = m.user_id AND m.state = 'active'
WHERE m.workspace_id = current_setting('slashobserve.workspace_id')::uuid;

-- name: GetWorkspaceMember :one
SELECT u.id, u.email, u.name, u.deactivated_at, u.install_admin_source, m.role, m.role_source, m.role_group, m.created_at
FROM workspace_members m JOIN users u ON u.id = m.user_id AND m.state = 'active'
WHERE m.workspace_id = current_setting('slashobserve.workspace_id')::uuid AND u.id = @id;

-- name: GetUserForMembership :one
SELECT u.id, u.email, u.name, u.groups, u.first_user, coalesce(m.role, '')::text AS role, coalesce(m.role_source, '')::text AS role_source
FROM users u
LEFT JOIN workspace_members m ON m.user_id = u.id AND m.state = 'active' AND m.workspace_id = current_setting('slashobserve.workspace_id')::uuid
WHERE u.id = @id
FOR UPDATE OF u;

-- name: DeleteMemberTeamMemberships :execrows
DELETE FROM team_members WHERE user_id = @user_id AND workspace_id = current_setting('slashobserve.workspace_id')::uuid;

-- name: DeleteMemberFolderPermissions :execrows
DELETE FROM folder_permissions WHERE user_id = @user_id AND workspace_id = current_setting('slashobserve.workspace_id')::uuid;

-- name: ListInstallUsers :many
SELECT u.id, u.email, u.name, u.created_at, u.deactivated_at, u.install_admin_source,
  (SELECT count(*) FROM workspace_members m WHERE m.user_id = u.id AND m.state = 'active')::integer AS workspace_count
FROM users u
WHERE sqlc.narg('cursor_created_at')::timestamptz IS NULL
  OR (u.created_at, u.id) > (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid)
ORDER BY u.created_at, u.id
LIMIT @row_limit OFFSET @row_offset;

-- name: CountInstallUsers :one
SELECT count(*)::integer FROM users;

-- name: LockUserInstallAdmin :one
SELECT id, name, install_admin_source FROM users WHERE id = @id FOR UPDATE;
