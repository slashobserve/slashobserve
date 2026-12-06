-- name: UpsertUser :one
INSERT INTO users (oidc_issuer, oidc_subject, email, name, groups, first_user)
VALUES (@oidc_issuer, @oidc_subject, @email, @name, coalesce(@groups::text[], '{}'), NOT EXISTS (SELECT 1 FROM users))
ON CONFLICT (oidc_issuer, oidc_subject)
DO UPDATE SET email = EXCLUDED.email, name = EXCLUDED.name, groups = EXCLUDED.groups,
  last_login_at = CASE WHEN users.deactivated_at IS NULL THEN now() ELSE users.last_login_at END,
  last_seen_at = CASE WHEN users.deactivated_at IS NULL THEN now() ELSE users.last_seen_at END
RETURNING id, email, name, created_at, deactivated_at, first_user, install_admin_source, (xmax = 0)::boolean AS inserted;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3);

-- name: GetSessionUser :one
SELECT u.id, u.email, u.name, u.last_seen_at, coalesce(m.role, '')::text AS role, u.install_admin_source, s.id AS session_id, (u.groups || ARRAY(SELECT t.name FROM team_members tm JOIN teams t ON t.id = tm.team_id WHERE tm.user_id = u.id ORDER BY t.name))::text[] AS groups
FROM sessions s JOIN users u ON u.id = s.user_id
LEFT JOIN workspace_members m ON m.user_id = u.id AND m.workspace_id = current_setting('slashobserve.workspace_id')::uuid
WHERE s.token_hash = @token_hash AND s.kind = @kind AND s.expires_at > now() AND u.deactivated_at IS NULL;

-- name: ListPersonWorkspaces :many
SELECT w.id, w.slug, w.name, w.state, m.role FROM workspace_members m
JOIN workspaces w ON w.id = m.workspace_id
WHERE m.user_id = $1 AND w.state IN ('active', 'suspended')
ORDER BY m.created_at, m.workspace_id;

-- name: TouchUserSeen :exec
UPDATE users SET last_seen_at = now()
WHERE id = @id AND last_seen_at < now() - @min_age::interval;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= now();

-- name: CreateLoginState :execrows
INSERT INTO oidc_login_states (state_hash, nonce, code_verifier, return_to, expires_at)
SELECT @state_hash, @nonce, @code_verifier, @return_to, @expires_at
WHERE (SELECT count(*) FROM oidc_login_states) < @max_outstanding::bigint;

-- name: ConsumeLoginState :one
DELETE FROM oidc_login_states
WHERE state_hash = $1 AND expires_at > now()
RETURNING nonce, code_verifier, return_to;

-- name: DeleteExpiredLoginStates :exec
DELETE FROM oidc_login_states WHERE expires_at <= now();

-- name: ListInstallAdminContacts :many
SELECT name, email FROM users
WHERE install_admin_source IS NOT NULL AND deactivated_at IS NULL
ORDER BY created_at, id
LIMIT @row_limit;
